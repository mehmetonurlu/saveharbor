// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------- sahte Firebase (kurallar hariç)

type fakeDB struct {
	mu   sync.Mutex
	tree Tree
	subs map[int]*fsub
	seq  int
	now  int64
	deny string // bu önekle başlayan yollar 401 (yayınlanmamış kuralları taklit eder)
	// denyKeys: yazılan nesnede bu anahtarlardan biri varsa 401 (yayınlanmamış alan kuralları)
	denyKeys []string
}

type fsub struct {
	path string
	ch   chan string
}

func newFake(t *testing.T) (*fakeDB, *httptest.Server) {
	f := &fakeDB{subs: map[int]*fsub{}, now: time.Now().UnixMilli()}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close) // kullanıcıların bağlantıları ondan önce kapanır
	return f, srv
}

func (f *fakeDB) resolve(v any, path string) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if sv, ok := m[".sv"]; ok {
		if sv == "timestamp" {
			f.now++
			return float64(f.now)
		}
		if im, ok := sv.(map[string]any); ok {
			cur, _ := f.tree.Get(path).(float64)
			return cur + im["increment"].(float64)
		}
	}
	out := map[string]any{}
	for k, x := range m {
		out[k] = f.resolve(x, path+"/"+k)
	}
	return out
}

func (f *fakeDB) set(path string, v any) {
	f.tree.Set(path, f.resolve(v, path))
	for _, s := range f.subs {
		sp := "/" + strings.Trim(s.path, "/")
		cp := "/" + strings.Trim(path, "/")
		var rel string
		var data any
		switch {
		case strings.HasPrefix(cp+"/", sp+"/"):
			rel = strings.TrimPrefix(cp, sp)
			if rel == "" {
				rel = "/"
			}
			data = f.tree.Get(cp)
		case strings.HasPrefix(sp+"/", cp+"/"):
			rel, data = "/", f.tree.Get(sp)
		default:
			continue
		}
		b, _ := json.Marshal(map[string]any{"path": rel, "data": data})
		select {
		case s.ch <- "event: put\ndata: " + string(b) + "\n\n":
		default:
		}
	}
}

func (f *fakeDB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/auth" {
		var b struct{ PostBody string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		q, _ := url.ParseQuery(b.PostBody)
		tok := q.Get("id_token") + q.Get("access_token")
		uid := strings.TrimPrefix(strings.TrimPrefix(tok, "id-"), "acc-")
		_ = json.NewEncoder(w).Encode(map[string]string{"idToken": "tok-" + uid, "localId": uid, "expiresIn": "3600"})
		return
	}
	if !strings.HasPrefix(r.URL.Query().Get("auth"), "tok-") {
		w.WriteHeader(401)
		_, _ = io.WriteString(w, `{"error":"Permission denied"}`)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, ".json")
	f.mu.Lock()
	if f.deny != "" && strings.HasPrefix(path, f.deny) {
		f.mu.Unlock()
		w.WriteHeader(401)
		_, _ = io.WriteString(w, `{"error":"Permission denied"}`)
		return
	}
	switch r.Method {
	case "GET":
		if r.Header.Get("Accept") == "text/event-stream" {
			f.seq++
			id := f.seq
			s := &fsub{path: path, ch: make(chan string, 256)}
			f.subs[id] = s
			b, _ := json.Marshal(map[string]any{"path": "/", "data": f.tree.Get(path)})
			f.mu.Unlock()
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: put\ndata: "+string(b)+"\n\n")
			w.(http.Flusher).Flush()
			defer func() { f.mu.Lock(); delete(f.subs, id); f.mu.Unlock() }()
			for {
				select {
				case <-r.Context().Done():
					return
				case m := <-s.ch:
					_, _ = io.WriteString(w, m)
					w.(http.Flusher).Flush()
				}
			}
		}
		v := f.tree.Get(path)
		q := r.URL.Query()
		if m, ok := v.(map[string]any); ok && q.Get("orderBy") == `"$key"` {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			uq := func(s string) string { return strings.Trim(s, `"`) }
			if s := q.Get("startAt"); s != "" {
				var ks []string
				for _, k := range keys {
					if k >= uq(s) {
						ks = append(ks, k)
					}
				}
				keys = ks
			}
			if s := q.Get("endAt"); s != "" {
				var ks []string
				for _, k := range keys {
					if k <= uq(s) {
						ks = append(ks, k)
					}
				}
				keys = ks
			}
			var n int
			if _, err := fmt.Sscanf(q.Get("limitToLast"), "%d", &n); err == nil && n < len(keys) {
				keys = keys[len(keys)-n:]
			}
			if _, err := fmt.Sscanf(q.Get("limitToFirst"), "%d", &n); err == nil && n < len(keys) {
				keys = keys[:n]
			}
			out := map[string]any{}
			for _, k := range keys {
				out[k] = m[k]
			}
			v = out
		}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(v)
		return
	case "PUT":
		var v any
		_ = json.NewDecoder(r.Body).Decode(&v)
		f.set(path, v)
	case "PATCH":
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		for _, v := range m {
			if o, ok := v.(map[string]any); ok {
				for _, k := range f.denyKeys {
					if _, bad := o[k]; bad {
						f.mu.Unlock()
						w.WriteHeader(401)
						_, _ = io.WriteString(w, `{"error":"Permission denied"}`)
						return
					}
				}
			}
		}
		for k, v := range m {
			f.set(strings.TrimRight(path, "/")+"/"+k, v)
		}
	case "DELETE":
		f.set(path, nil)
	}
	f.mu.Unlock()
	_, _ = io.WriteString(w, "{}")
}

// ---------------------------------------------------------------- yardımcılar

type user struct {
	s       *Service
	mu      sync.Mutex
	notices []Notice
	game    Status
	opts    Options
	view    string
}

func newUser(t *testing.T, srv *httptest.Server, uid, name, email string) *user {
	u := &user{opts: Options{EmailFind: true}}
	c := New(Config{APIKey: "k", DatabaseURL: srv.URL}, func(context.Context) (string, string, error) { return "acc-" + uid, "id-" + uid, nil })
	c.AuthURL = srv.URL + "/auth"
	s := NewService(c)
	s.ProfileF = func() Profile { return Profile{Name: name, Email: email, Photo: "https://example.com/" + uid + ".jpg"} }
	s.OptionsF = func() Options { u.mu.Lock(); defer u.mu.Unlock(); return u.opts }
	s.StatusF = func() Status { u.mu.Lock(); defer u.mu.Unlock(); return u.game }
	s.Viewing = func() string { u.mu.Lock(); defer u.mu.Unlock(); return u.view }
	s.OnNotice = func(n Notice) { u.mu.Lock(); u.notices = append(u.notices, n); u.mu.Unlock() }
	u.s = s
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go s.Run(ctx)
	waitFor(t, uid+" bağlansın", func() bool {
		v := s.View()
		if v.Error != "" {
			t.Log(v.State, v.Error)
		}
		return v.Ready && v.Code != ""
	})
	return u
}

func (u *user) has(kind, text string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, n := range u.notices {
		if n.Kind == kind && strings.Contains(n.Text, text) {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); time.Sleep(15 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("zaman aşımı: %s", what)
}

var bg = context.Background()

// ---------------------------------------------------------------- testler

func init() { SettleDelay = 30 * time.Millisecond }

func TestFriendsChatsGroups(t *testing.T) {
	_, srv := newFake(t)
	a := newUser(t, srv, "alice", "Ayşe", "ayse@example.com")
	b := newUser(t, srv, "bob", "Burak", "Burak@Example.com")
	c := newUser(t, srv, "can", "Can", "can@example.com")

	// Kodla bul, istek gönder.
	p, err := a.s.Find(bg, "sh-"+strings.ToLower(b.s.View().Code))
	if err != nil || p.UID != "bob" || p.Name != "Burak" {
		t.Fatalf("Find: %+v %v", p, err)
	}
	if _, err := a.s.Find(bg, a.s.View().Code); err == nil {
		t.Fatal("kendini bulabildi")
	}
	if r, err := a.s.SendRequest(bg, "bob"); err != nil || r != "sent" {
		t.Fatal(r, err)
	}
	if _, err := a.s.SendRequest(bg, "bob"); err == nil {
		t.Fatal("ikinci istek gitti")
	}
	waitFor(t, "B isteği görsün", func() bool { return len(b.s.View().Incoming) == 1 && b.has("request", "Ayşe") })
	if len(a.s.View().Outgoing) != 1 {
		t.Fatal("A gönderilenlerde görmüyor")
	}
	if err := b.s.Accept(bg, "alice"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "A kabulü görsün", func() bool { return len(a.s.View().Friends) == 1 && a.has("accepted", "Burak") })
	waitFor(t, "istekler temizlensin", func() bool { return len(a.s.View().Outgoing) == 0 && len(b.s.View().Incoming) == 0 })

	// Durum: A oyuna girer, B görür ve bildirim alır.
	waitFor(t, "B, A'yı çevrimiçi görsün", func() bool { f := b.s.View().Friends; return len(f) == 1 && f[0].State == "online" })
	a.mu.Lock()
	a.game = Status{Game: "Cyberpunk 2077", AppID: 1091500, Since: 1}
	a.mu.Unlock()
	a.s.Kick()
	waitFor(t, "B oyunu görsün", func() bool {
		f := b.s.View().Friends
		return len(f) == 1 && f[0].State == "game" && f[0].Game == "Cyberpunk 2077" && f[0].AppID == 1091500
	})
	waitFor(t, "oyun bildirimi", func() bool { return b.has("game", "Ayşe şu an Cyberpunk 2077") })
	// Görünmez mod
	a.mu.Lock()
	a.opts.Invisible = true
	a.mu.Unlock()
	a.s.OptionsChanged(bg)
	waitFor(t, "görünmez", func() bool {
		f := b.s.View().Friends
		return len(f) == 1 && f[0].State == "offline" && f[0].LastSeen == 0
	})

	// E-postayla bul (büyük/küçük harf fark etmez), kapatınca bulunamasın.
	if p, err := c.s.Find(bg, "burak@example.COM"); err != nil || p.UID != "bob" {
		t.Fatal("e-posta:", p, err)
	}
	b.mu.Lock()
	b.opts.EmailFind = false
	b.mu.Unlock()
	b.s.OptionsChanged(bg)
	if _, err := c.s.Find(bg, "burak@example.com"); err == nil {
		t.Fatal("e-postayla bulunmayı kapatınca hâlâ bulundu")
	}

	// Birebir sohbet
	cid, err := a.s.OpenDM(bg, "bob")
	if err != nil || cid != DMID("alice", "bob") {
		t.Fatal(cid, err)
	}
	if err := a.s.Send(bg, cid, "  selam Burak!\nnasılsın  "); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "B mesajı görsün", func() bool {
		v := b.s.View()
		return v.Unread == 1 && len(v.Chats) == 1 && v.Chats[0].Name == "Ayşe" && v.Chats[0].Last == "selam Burak! …"
	})
	waitFor(t, "mesaj bildirimi", func() bool { return b.has("message", "Ayşe: selam Burak!") })
	if a.s.View().Chats[0].Name != "Burak" || a.s.View().Unread != 0 {
		t.Fatalf("A'nın listesi: %+v", a.s.View().Chats)
	}
	// B sohbeti açıkken bildirim gelmesin.
	b.mu.Lock()
	b.view = cid
	b.mu.Unlock()
	_ = a.s.Send(bg, cid, "ikinci")
	waitFor(t, "ikinci mesaj", func() bool { return b.s.View().Unread == 2 })
	time.Sleep(4 * SettleDelay)
	if b.has("message", "ikinci") {
		t.Fatal("açık sohbet için bildirim geldi")
	}
	msgs, err := b.s.Messages(bg, cid, "", "", 0)
	if err != nil || len(msgs) != 2 || msgs[0].Text != "selam Burak!\nnasılsın" || msgs[0].FromName != "Ayşe" || msgs[1].Text != "ikinci" {
		t.Fatalf("mesajlar: %+v %v", msgs, err)
	}
	newer, _ := b.s.Messages(bg, cid, msgs[0].ID, "", 0)
	if len(newer) != 1 || newer[0].ID != msgs[1].ID {
		t.Fatalf("after: %+v", newer)
	}
	older, _ := b.s.Messages(bg, cid, "", msgs[1].ID, 10)
	if len(older) != 1 || older[0].ID != msgs[0].ID {
		t.Fatalf("before: %+v", older)
	}
	_ = b.s.MarkRead(bg, cid)
	waitFor(t, "okundu", func() bool { return b.s.View().Unread == 0 })

	// Grup: A, B ve C (C önce A'nın arkadaşı olur, e-postayla değil kodla)
	if _, err := c.s.SendRequest(bg, "alice"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "A, C'nin isteğini görsün", func() bool { return len(a.s.View().Incoming) == 1 })
	// A da C'ye istek yollarsa (karşılıklı) kabul sayılır.
	if r, err := a.s.SendRequest(bg, "can"); err != nil || r != "accepted" {
		t.Fatal(r, err)
	}
	waitFor(t, "A-C arkadaş", func() bool { return len(c.s.View().Friends) == 1 && len(a.s.View().Friends) == 2 })
	if _, err := a.s.CreateGroup(bg, "  ", []string{"bob"}); err == nil {
		t.Fatal("boş adla grup kuruldu")
	}
	if _, err := a.s.CreateGroup(bg, "Ekip", []string{"yabanci"}); err == nil {
		t.Fatal("arkadaş olmayanla grup kuruldu")
	}
	gid, err := a.s.CreateGroup(bg, "  Gece   Ekibi ", []string{"bob", "can", "yabanci"})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "B ve C grubu görsün", func() bool {
		return chat(b.s.View(), gid).Name == "Gece Ekibi" && chat(c.s.View(), gid).Unread == 1
	})
	g, err := b.s.Group(bg, gid)
	if err != nil || len(g.Members) != 3 || g.Owner != "alice" || g.Members[0].UID != "alice" {
		t.Fatalf("grup: %+v %v", g, err)
	}
	if err := b.s.GroupRename(bg, gid, "x"); err == nil {
		t.Fatal("üye adı değiştirebildi")
	}
	_ = c.s.Send(bg, gid, "ben de buradayım")
	waitFor(t, "A grup mesajı bildirimi", func() bool { return a.has("message", "Can · Gece Ekibi: ben de buradayım") })
	if err := a.s.GroupRename(bg, gid, "Hafta Sonu"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "yeni ad", func() bool { return chat(c.s.View(), gid).Name == "Hafta Sonu" })
	if err := a.s.GroupKick(bg, gid, "can"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "C listeden düşsün", func() bool { return chat(c.s.View(), gid).ID == "" })
	// Kuran ayrılınca yönetim B'ye geçer.
	if err := a.s.GroupLeave(bg, gid); err != nil {
		t.Fatal(err)
	}
	g, _ = b.s.Group(bg, gid)
	if g.Owner != "bob" || len(g.Members) != 1 {
		t.Fatalf("ayrılınca: %+v", g)
	}
	// Tek kalan ayrılınca grup silinir.
	if err := b.s.GroupLeave(bg, gid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "grup silinsin", func() bool { return chat(b.s.View(), gid).ID == "" })

	// Engelle: arkadaşlık iki taraftan da gider, engelleyen istek yollayamaz.
	if err := b.s.Block(bg, "alice"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "engel", func() bool {
		return len(a.s.View().Friends) == 1 && len(b.s.View().Friends) == 0 && len(b.s.View().Blocked) == 1
	})
	if _, err := b.s.SendRequest(bg, "alice"); err == nil || !strings.Contains(err.Error(), "engel") {
		t.Fatal("engellediğine istek:", err)
	}
	if _, err := b.s.OpenDM(bg, "alice"); err != nil {
		// sohbet zaten listede olduğu için açılır; mesaj ise kurallar yüzünden gitmez (sahte sunucuda kural yok)
		t.Log(err)
	}
	_ = b.s.Unblock(bg, "alice")
	waitFor(t, "engel kalksın", func() bool { return len(b.s.View().Blocked) == 0 })
	if err := a.s.Unfriend(bg, "can"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "arkadaşlıktan çıkar", func() bool { return len(c.s.View().Friends) == 0 && len(a.s.View().Friends) == 0 })
}

func chat(v View, id string) ChatItem {
	for _, c := range v.Chats {
		if c.ID == id {
			return c
		}
	}
	return ChatItem{}
}

func TestCodeKeptAcrossRestart(t *testing.T) {
	_, srv := newFake(t)
	a := newUser(t, srv, "alice", "Ayşe", "")
	code := a.s.View().Code
	a2 := newUser(t, srv, "alice", "Ayşe Yılmaz", "")
	if a2.s.View().Code != code {
		t.Fatalf("kod değişti: %s → %s", code, a2.s.View().Code)
	}
}

func TestTreeAndHelpers(t *testing.T) {
	var tr Tree
	_ = tr.Apply(Event{Type: "put", Path: "/", Data: json.RawMessage(`{"fr":{"x":{"n":"X"}},"ch":{"c1":{"un":2}}}`)})
	_ = tr.Apply(Event{Type: "patch", Path: "/ch/c1", Data: json.RawMessage(`{"un":3,"last":"hi"}`)})
	_ = tr.Apply(Event{Type: "put", Path: "/fr/x", Data: json.RawMessage(`null`)})
	if tr.Get("fr") != nil {
		t.Fatal("boş düğüm silinmedi")
	}
	if Num(tr.Map("ch/c1"), "un") != 3 || Str(tr.Map("ch/c1"), "last") != "hi" {
		t.Fatal(tr.Root)
	}
	_ = tr.Apply(Event{Type: "put", Path: "/", Data: json.RawMessage(`null`)})
	if tr.Root != nil {
		t.Fatal("kök silinmedi")
	}
	prev := ""
	for i := 0; i < 2000; i++ {
		id := PushID()
		if len(id) != 20 || id <= prev {
			t.Fatalf("sıra bozuk: %s <= %s", id, prev)
		}
		prev = id
	}
	if NormalizeCode(" sh-7k2 qmx ") != "7K2QMX" || NormalizeCode("SH7K2QMX") != "7K2QMX" {
		t.Fatal("kod")
	}
	if DMID("b", "a") != "dm-a-b" || len(dmMembers("dm-a-b")) != 2 {
		t.Fatal("dm")
	}
	if preview("  uzun\nikinci satır") != "uzun …" {
		t.Fatal(preview("  uzun\nikinci satır"))
	}
	if !IsPermission(&Error{Status: 401, Msg: "Permission denied"}) || IsPermission(&Error{Status: 401, Msg: "Auth token is expired"}) {
		t.Fatal("izin")
	}
}

func TestEmailKeyAndLegacyCleanup(t *testing.T) {
	for in, want := range map[string]string{
		" Burak.Kaya@Gmail.com ": "burak,kaya@gmail,com",
		"a@b":                    "a@b",
		"yok":                    "",
		"@x.com":                 "",
		"a/b@x.com":              "",
		"a#b@x.com":              "",
	} {
		if got := EmailKey(in); got != want {
			t.Errorf("EmailKey(%q) = %q, want %q", in, got, want)
		}
	}
	f, srv := newFake(t)
	// 0.7.1'in yazdığı özetli kayıt: yeni sürüm açılınca silinmeli, yenisi yazılmalı.
	f.set("emails/"+EmailHash("dana@example.com"), "dana")
	f.set("emails/"+EmailHash("someone@example.com"), "mallory") // başkasının kaydına dokunulmaz
	d := newUser(t, srv, "dana", "Dana", "Dana@Example.com")
	waitFor(t, "yeni kayıt", func() bool {
		var uid string
		_ = d.s.C.Get(bg, "em/"+EmailKey("dana@example.com"), nil, &uid)
		return uid == "dana"
	})
	var legacy, other string
	_ = d.s.C.Get(bg, "emails/"+EmailHash("dana@example.com"), nil, &legacy)
	_ = d.s.C.Get(bg, "emails/"+EmailHash("someone@example.com"), nil, &other)
	if legacy != "" || other != "mallory" {
		t.Fatalf("eski kayıt: %q, başkasınınki: %q", legacy, other)
	}
	// Eski (kapılabilen) kayıtlar artık aramada kullanılmaz.
	e := newUser(t, srv, "eve", "Eve", "eve@example.com")
	waitFor(t, "eve hazır", func() bool { return e.s.View().Code != "" })
	if _, err := e.s.Find(bg, "someone@example.com"); err == nil {
		t.Fatal("eski özet kaydıyla biri bulundu")
	}
}

func TestEmailFallbackBeforeNewRules(t *testing.T) {
	f, srv := newFake(t)
	f.deny = "/em/"
	g := newUser(t, srv, "gul", "Gül", "gul@example.com")
	waitFor(t, "eski kayıt yazılsın", func() bool {
		var uid string
		_ = g.s.C.Get(bg, "emails/"+EmailHash("gul@example.com"), nil, &uid)
		return uid == "gul"
	})
	h := newUser(t, srv, "hakan", "Hakan", "hakan@example.com")
	waitFor(t, "hakan hazır", func() bool { return h.s.View().Code != "" })
	if p, err := h.s.Find(bg, "GUL@example.com"); err != nil || p.UID != "gul" {
		t.Fatal("eski kurallarla e-postayla bulunamadı:", p, err)
	}
}

// 1.0.1: eski sürümdeki arkadaş oyun olmayan bir programı "oynuyor" diye yayınlasa da bildirim olmaz.
func TestNoGameNoticeForNonGamePrograms(t *testing.T) {
	old, cur := &Tree{}, &Tree{}
	_ = old.Apply(Event{Type: "put", Path: "/", Data: json.RawMessage(`{"fr":{"a":{"n":"Ali"},"b":{"n":"Bora"}}}`)})
	_ = cur.Apply(Event{Type: "put", Path: "/", Data: json.RawMessage(`{"fr":{"a":{"n":"Ali"},"b":{"n":"Bora"}},
		"st":{"a":{"s":"game","g":"Microsoft 365 Apps for enterprise - tr-tr"},"b":{"s":"game","g":"Forza Horizon 5"}}}`)})
	out, _ := diff(old, cur, "me", "")
	if len(out) != 1 || out[0].From != "b" || out[0].Body != "Forza Horizon 5" {
		t.Fatalf("yalnızca gerçek oyun bildirilmeli: %+v", out)
	}
}

func TestProfileBioShowcase(t *testing.T) {
	_, srv := newFake(t)
	a := newUser(t, srv, "alice", "Ayşe", "ayse@example.com")
	b := newUser(t, srv, "bob", "Burak", "burak@example.com")
	if err := a.s.SetBio(bg, "  Co-op   sever "); err != nil {
		t.Fatal(err)
	}
	if err := a.s.SetBio(bg, "www.x.com"); err == nil {
		t.Fatal("link accepted")
	}
	for i := 0; i < MaxShowcase; i++ {
		if err := a.s.AddShowcase(bg, ShowItem{Name: fmt.Sprint("Game ", i), Key: fmt.Sprint("game ", i), AppID: 10 + i, Seconds: int64(i * 3600)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.s.AddShowcase(bg, ShowItem{Name: "One more", Key: "one more"}); err != ErrShowcaseFull {
		t.Fatalf("7th game: %v", err)
	}
	if err := a.s.AddShowcase(bg, ShowItem{Name: "Game 0", Key: "game 0", Seconds: 5}); err != nil {
		t.Fatal("re-adding an existing game should work:", err)
	}
	if !a.s.Showcased("Game 3") {
		t.Fatal("Showcased")
	}
	// Süre sadece artar.
	a.s.ShowcaseTime(bg, "game 2", 100)
	a.s.ShowcaseTime(bg, "game 2", 99999)
	p, err := b.s.Profile(bg, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Ayşe" || p.Bio != "Co-op sever" || len(p.Showcase) != MaxShowcase || p.Showcase[0].Name != "Game 0" || p.Showcase[2].Seconds != 99999 || p.Showcase[1].AppID != 11 {
		t.Fatalf("profile: %+v", p)
	}
	if err := a.s.RemoveShowcase(bg, ShowID("game 1")); err != nil {
		t.Fatal(err)
	}
	if err := a.s.RemoveShowcase(bg, "../x"); err == nil {
		t.Fatal("bad id accepted")
	}
	if p, _ := b.s.Profile(bg, "alice"); len(p.Showcase) != MaxShowcase-1 {
		t.Fatal("remove", len(p.Showcase))
	}
	if err := a.s.SetBio(bg, ""); err != nil {
		t.Fatal(err)
	}
	if p, _ := b.s.Profile(bg, "alice"); p.Bio != "" {
		t.Fatal("bio not cleared")
	}
	// Eski sürüm pub/'u baştan yazsa da profil kalır (ayrı düğüm).
	if mine, err := a.s.Profile(bg, "alice"); err != nil || len(mine.Showcase) != MaxShowcase-1 {
		t.Fatal("own profile", err)
	}
}

func TestPollModeInterval(t *testing.T) {
	s := &Service{}
	if s.pollEvery() != PollEvery {
		t.Fatal("poll interval")
	}
	s.Viewing = func() string { return "dm-a-b" }
	if s.pollEvery() != PollEveryChat {
		t.Fatal("chat poll interval")
	}
}
