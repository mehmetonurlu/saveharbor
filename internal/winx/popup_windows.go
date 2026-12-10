// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

// SaveHarbor'un kendi bildirim kartları (Steam'deki gibi sağ altta beliren küçük pencereler).
//
// Neden Windows bildirimi değil? Windows 10/11 "Odaklanma yardımı / Rahatsız etmeyin" oyun oynarken ve
// tam ekran uygulamalarda bildirimleri varsayılan olarak susturuyor. Bu kartlar kendi penceremiz olduğu için
// pencereli ve kenarlıksız tam ekran oyunların üstünde de görünür. Özel (exclusive) tam ekran DirectX
// oyunlarında üstte pencere göstermek oyunu küçültebileceği için o sırada gelenler bekletilir ve oyundan
// çıkınca gösterilir.
//
// Oyunu asla küçültmemek için (0.7.6):
//   - kart hiçbir zaman odak almaz (NOACTIVATE + MA_NOACTIVATE);
//   - önde tam ekran bir pencere (oyun, tam ekran video) varken karta tıklamak SaveHarbor'u ÖNE GETİRMEZ;
//     kart "SaveHarbor'u açınca burası açılacak" der, sayfa sonraki açılışa saklanır (OnLater);
//   - oyun sırasında kart daha kısa durur, aynı sohbetten/arkadaştan gelenler tek kartta birleşir,
//     ses en fazla 4 sn'de bir çalar; kullanıcı isterse oyunda sessiz ya da "oyundan sonra" seçebilir.
//
// Bütün kartlar kendi iş parçacığında, kendi mesaj döngüsüyle çalışır; ShowPopup her yerden çağrılabilir.

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"saveharbor/internal/i18n"
)

var (
	gdi32 = syscall.NewLazyDLL("gdi32.dll")
	winmm = syscall.NewLazyDLL("winmm.dll")

	procPopGetMessageW                = user32.NewProc("GetMessageW")
	procPopTranslateMessage           = user32.NewProc("TranslateMessage")
	procPopDispatchMessageW           = user32.NewProc("DispatchMessageW")
	procPopSetTimer                   = user32.NewProc("SetTimer")
	procPopKillTimer                  = user32.NewProc("KillTimer")
	procPopBeginPaint                 = user32.NewProc("BeginPaint")
	procPopEndPaint                   = user32.NewProc("EndPaint")
	procPopFillRect                   = user32.NewProc("FillRect")
	procPopDrawTextW                  = user32.NewProc("DrawTextW")
	procPopInvalidateRect             = user32.NewProc("InvalidateRect")
	procPopDestroyWindow              = user32.NewProc("DestroyWindow")
	procPopSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procPopSetWindowRgn               = user32.NewProc("SetWindowRgn")
	procPopSystemParametersInfoW      = user32.NewProc("SystemParametersInfoW")
	procPopTrackMouseEvent            = user32.NewProc("TrackMouseEvent")
	procPopLoadCursorW                = user32.NewProc("LoadCursorW")

	procPopCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procPopCreatePen              = gdi32.NewProc("CreatePen")
	procPopCreateFontW            = gdi32.NewProc("CreateFontW")
	procPopSelectObject           = gdi32.NewProc("SelectObject")
	procPopDeleteObject           = gdi32.NewProc("DeleteObject")
	procPopSetTextColor           = gdi32.NewProc("SetTextColor")
	procPopSetBkMode              = gdi32.NewProc("SetBkMode")
	procPopEllipse                = gdi32.NewProc("Ellipse")
	procPopPolyline               = gdi32.NewProc("Polyline")
	procPopCreatePolygonRgn       = gdi32.NewProc("CreatePolygonRgn")
	procPopCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procPopCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procPopBitBlt                 = gdi32.NewProc("BitBlt")
	procPopDeleteDC               = gdi32.NewProc("DeleteDC")
	procPopGetStockObject         = gdi32.NewProc("GetStockObject")

	procPopPlaySoundW                   = winmm.NewProc("PlaySoundW")
	procPopSHQueryUserNotificationState = shell32.NewProc("SHQueryUserNotificationState")

	procFsGetWindowRect     = user32.NewProc("GetWindowRect")
	procFsMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	procFsGetMonitorInfoW   = user32.NewProc("GetMonitorInfoW")
	procFsGetClassNameW     = user32.NewProc("GetClassNameW")
	procFsGetWindowLongW    = user32.NewProc("GetWindowLongW")
)

// PopupMsg bir bildirim kartı.
type PopupMsg struct {
	Kind     string // message, game, request, accepted, info
	Kicker   string // üstteki küçük başlık (YENİ MESAJ, OYUNA GİRDİ…)
	Title    string // kişi adı
	Text     string // mesaj / oyun adı
	Initials string // yuvarlak avatarın içindeki harfler
	Key      string // aynı anahtarlı kart ekrandaysa yenisi onu günceller (aynı sohbet, aynı arkadaş)
	Route    string // tepsi bildirimine düşülürse tıklanınca gidilecek sayfa
	Sound    bool
	OnClick  func() // normal tıklama: SaveHarbor'u açar
	OnLater  func() // önde tam ekran oyun varken tıklama: pencere açılmaz, sayfa sonraya saklanır

	// 0.8.0 (Birlikte Oyna daveti):
	Actions  []PopupAction // kartın sağ altındaki düğmeler (ör. Reddet / Kabul); tıklayınca kart kapanır
	Deadline time.Time     // doluysa kart bu ana kadar ekranda kalır, altta geri sayım çizgisi
	Urgent   bool          // "oyundan sonra göster" seçiliyken de hemen gösterilir (davetler)

	n int // birleşen bildirim sayısı
}

// PopupAction bir kart düğmesi.
type PopupAction struct {
	Label   string
	Primary bool
	Do      func()
}

// PopupFallback kart penceresi açılamazsa çağrılır (ör. tepsi bildirimi göstermek için).
var PopupFallback func(PopupMsg)

// PopupState uygulama tarafından verilir: SaveHarbor'un bildiği bir oyun açık mı ve oyun sırasındaki
// bildirim tercihi ("show" | "quiet" = sessiz göster | "later" = oyundan sonra göster).
var PopupState func() (playing bool, mode string)

func popPolicy() (inGame bool, mode string) {
	playing, mode := false, "show"
	if PopupState != nil {
		playing, mode = PopupState()
	}
	return playing || ForegroundFullscreen(), mode
}

type popRect struct{ Left, Top, Right, Bottom int32 }

type popMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type popPaint struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     popRect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type popTrack struct {
	CbSize    uint32
	DwFlags   uint32
	HwndTrack uintptr
	HoverTime uint32
}

type popWin struct {
	hwnd    uintptr
	m       PopupMsg
	alpha   int
	phase   int // 0 beliriyor, 1 duruyor, 2 kayboluyor
	shownAt time.Time
	born    time.Time
	hold    time.Duration
	hover   bool
	tracked bool
	fast    bool // animasyon zamanlayıcısı hızlı (15 ms) mı; dururken 200 ms yeter
	maxLife time.Duration
	btns    []popRect // çizilen düğmelerin yerleri (Actions ile aynı sıra)
	hotBtn  int       // imlecin üstünde olduğu düğme (-1 yok)
}

const (
	popWake      = 0x8000 + 40 // WM_APP+40: kuyruğu işle
	popTimerAnim = 1
	popTimerHeld = 2
	popMax       = 3
	popHold      = 7 * time.Second  // normalde kartın ekranda kalma süresi
	popHoldGame  = 5 * time.Second  // oyun sırasında daha kısa
	popMaxLife   = 30 * time.Second // üstünde imleç dursa bile (oyunda imleç köşeye park etmiş olabilir)
	popSoundGap  = 4 * time.Second  // iki bildirim sesi arasında en az
	popMaxHeld   = 50
)

var pop struct {
	once    sync.Once
	ready   chan struct{}
	mu      sync.Mutex
	queue   []PopupMsg
	host    uintptr
	cb      uintptr
	cls     *uint16
	wins    []*popWin // sadece kart iş parçacığında kullanılır (eskiden yeniye)
	byHwnd  map[uintptr]*popWin
	held    []PopupMsg // tam ekran oyun sırasında bekletilenler (sadece kart iş parçacığında)
	heldSnd bool
	sndAt   time.Time
}

// ShowPopup bir bildirim kartı gösterir. Her iş parçacığından çağrılabilir.
func ShowPopup(m PopupMsg) {
	pop.once.Do(startPopupThread)
	<-pop.ready
	pop.mu.Lock()
	pop.queue = append(pop.queue, m)
	host := pop.host
	pop.mu.Unlock()
	if host != 0 {
		procPostMessageW.Call(host, popWake, 0, 0)
	} else if PopupFallback != nil {
		PopupFallback(m)
	}
}

// FullscreenBusy özel tam ekran bir DirectX uygulaması (çoğu eski oyun) ya da sunum modu açık mı.
func FullscreenBusy() bool {
	if procPopSHQueryUserNotificationState.Find() != nil {
		return false
	}
	var st int32
	r, _, _ := procPopSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&st)))
	if r != 0 { // S_OK değil
		return false
	}
	return st == 3 || st == 4 // QUNS_RUNNING_D3D_FULL_SCREEN, QUNS_PRESENTATION_MODE
}

type popMonInfo struct {
	CbSize    uint32
	RcMonitor popRect
	RcWork    popRect
	DwFlags   uint32
}

// ForegroundFullscreen öndeki pencere bulunduğu ekranı tamamen kaplıyor ve başlık çubuğu yok mu
// (kenarlıksız/tam ekran oyun, tam ekran video). Masaüstü ve görev çubuğu sayılmaz.
func ForegroundFullscreen() bool {
	h, _, _ := procGetForegroundWindow.Call()
	if h == 0 || procFsGetMonitorInfoW.Find() != nil {
		return false
	}
	var cls [64]uint16
	n, _, _ := procFsGetClassNameW.Call(h, uintptr(unsafe.Pointer(&cls[0])), uintptr(len(cls)))
	switch syscall.UTF16ToString(cls[:n]) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "SaveHarborPopup":
		return false
	}
	style, _, _ := procFsGetWindowLongW.Call(h, ^uintptr(15)) // GWL_STYLE (-16)
	if uint32(style)&0x00C00000 == 0x00C00000 {               // WS_CAPTION: normal (büyütülmüş) pencere
		return false
	}
	var r popRect
	if ok, _, _ := procFsGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return false
	}
	mon, _, _ := procFsMonitorFromWindow.Call(h, 2) // MONITOR_DEFAULTTONEAREST
	mi := popMonInfo{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := procFsGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return false
	}
	m := mi.RcMonitor
	return r.Left <= m.Left && r.Top <= m.Top && r.Right >= m.Right && r.Bottom >= m.Bottom
}

func startPopupThread() {
	pop.ready = make(chan struct{})
	pop.byHwnd = map[uintptr]*popWin{}
	go func() {
		runtime.LockOSThread()
		pop.cb = syscall.NewCallback(popProc)
		pop.cls = ptr("SaveHarborPopup")
		cursor, _, _ := procPopLoadCursorW.Call(0, 32649) // IDC_HAND
		wc := wndClassEx{LpfnWndProc: pop.cb, HInstance: moduleHandle(), LpszClassName: pop.cls, HCursor: cursor}
		wc.CbSize = uint32(unsafe.Sizeof(wc))
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		// Uyandırma mesajları için görünmez, sadece mesaj alan pencere (HWND_MESSAGE).
		host, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(pop.cls)), uintptr(unsafe.Pointer(ptr("SaveHarbor Bildirim"))),
			0, 0, 0, 0, 0, ^uintptr(2), 0, moduleHandle(), 0)
		pop.mu.Lock()
		pop.host = host
		pop.mu.Unlock()
		close(pop.ready)
		if host == 0 {
			return
		}
		var m popMsg
		for {
			r, _, _ := procPopGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			procPopTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procPopDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
}

// ---------------------------------------------------------------- kuyruk (kart iş parçacığında)

func popDrain() {
	pop.mu.Lock()
	q := pop.queue
	pop.queue = nil
	pop.mu.Unlock()
	if len(q) == 0 {
		return
	}
	inGame, mode := popPolicy()
	if !FullscreenBusy() && inGame && mode == "later" {
		// davetler beklemez (2 dk içinde cevap ister)
		var urgent, rest []PopupMsg
		for _, m := range q {
			if m.Urgent {
				urgent = append(urgent, m)
			} else {
				rest = append(rest, m)
			}
		}
		if len(urgent) > 0 {
			popShowAll(urgent, inGame, "show")
		}
		q = rest
		if len(q) == 0 {
			return
		}
	}
	if FullscreenBusy() || (inGame && mode == "later") {
		for _, m := range q {
			pop.heldSnd = pop.heldSnd || m.Sound
			pop.held = append(pop.held, m)
		}
		if len(pop.held) > popMaxHeld {
			pop.held = pop.held[len(pop.held)-popMaxHeld:]
		}
		procPopSetTimer.Call(pop.host, popTimerHeld, 2000, 0)
		return
	}
	popShowAll(q, inGame, mode)
}

// popFlushHeld oyundan çıkılınca bekleyenleri gösterir.
func popFlushHeld() {
	if len(pop.held) == 0 {
		procPopKillTimer.Call(pop.host, popTimerHeld)
		return
	}
	inGame, mode := popPolicy()
	if FullscreenBusy() || (inGame && mode == "later") {
		return
	}
	procPopKillTimer.Call(pop.host, popTimerHeld)
	h := popCompact(pop.held)
	snd := pop.heldSnd
	pop.held, pop.heldSnd = nil, false
	if len(h) <= 2 {
		for i := range h {
			h[i].Sound = h[i].Sound && snd
		}
		popShowAll(h, inGame, mode)
		return
	}
	total := 0
	for _, m := range h {
		total += max(1, m.n)
	}
	last := h[len(h)-1]
	sum := PopupMsg{Kind: "info", Kicker: i18n.T("WHILE YOU WERE PLAYING"), Title: i18n.Tf("%d new notifications", total),
		Text: last.Title + ": " + last.Text, Initials: "SH", Sound: snd, OnClick: last.OnClick, OnLater: last.OnLater, Route: last.Route}
	popShowAll([]PopupMsg{sum}, inGame, mode)
}

// popCompact aynı anahtarlı bildirimleri birleştirir: her anahtarın en yenisi, en yeni sırasında kalır;
// sayılar toplanır, biri sesliyse birleşen de seslidir.
func popCompact(h []PopupMsg) []PopupMsg {
	cnt, snd, last := map[string]int{}, map[string]bool{}, map[string]int{}
	for i, m := range h {
		if m.Key != "" {
			cnt[m.Key] += max(1, m.n)
			snd[m.Key] = snd[m.Key] || m.Sound
			last[m.Key] = i
		}
	}
	out := make([]PopupMsg, 0, len(h))
	for i, m := range h {
		m.n = max(1, m.n)
		if m.Key != "" {
			if last[m.Key] != i {
				continue
			}
			m.n, m.Sound = cnt[m.Key], snd[m.Key]
		}
		out = append(out, m)
	}
	return out
}

func popShowAll(q []PopupMsg, inGame bool, mode string) {
	sound := false
	q = popCompact(q)
	if len(q) > popMax {
		q = q[len(q)-popMax:]
	}
	for _, m := range q {
		if inGame && mode == "quiet" {
			m.Sound = false
		}
		if pw := popFind(m.Key); pw != nil {
			popMerge(pw, m, inGame)
			sound = sound || m.Sound
			continue
		}
		if !popCreate(m, inGame) && PopupFallback != nil {
			go PopupFallback(m)
			continue
		}
		sound = sound || m.Sound
	}
	if sound && time.Since(pop.sndAt) >= popSoundGap && procPopPlaySoundW.Find() == nil {
		pop.sndAt = time.Now()
		// Kullanıcının Windows ses şemasındaki "Anlık ileti bildirimi" sesi.
		procPopPlaySoundW.Call(uintptr(unsafe.Pointer(ptr("Notification.IM"))), 0, 0x10000|0x1|0x2) // SND_ALIAS|SND_ASYNC|SND_NODEFAULT
	}
}

// popFind ekrandaki (kaybolmakta olan dahil) aynı anahtarlı kart.
func popFind(key string) *popWin {
	if key == "" {
		return nil
	}
	for _, pw := range pop.wins {
		if pw.m.Key == key {
			return pw
		}
	}
	return nil
}

// popMerge yeni bildirimi ekrandaki karta yazar: yeni kart açılmaz, süre baştan başlar.
func popMerge(pw *popWin, m PopupMsg, inGame bool) {
	n := max(1, pw.m.n) + max(1, m.n)
	pw.m = m
	pw.m.n = n
	pw.shownAt, pw.born = time.Now(), time.Now()
	pw.hold, pw.maxLife = popHold, popMaxLife
	if inGame {
		pw.hold = popHoldGame
	}
	if !m.Deadline.IsZero() && time.Until(m.Deadline) > 0 {
		pw.hold, pw.maxLife = time.Until(m.Deadline), time.Until(m.Deadline)
	}
	if pw.phase == 2 {
		pw.phase = 0
	}
	popAnim(pw, true)
	procPopInvalidateRect.Call(pw.hwnd, 0, 0)
}

func popAnim(pw *popWin, fast bool) {
	if pw.fast == fast {
		return
	}
	pw.fast = fast
	iv := uintptr(200)
	if fast {
		iv = 15
	}
	procPopSetTimer.Call(pw.hwnd, popTimerAnim, iv, 0)
}

// ---------------------------------------------------------------- pencereler

func popSize() (w, h, gap, margin int) {
	return ScaleDPI(360), ScaleDPI(96), ScaleDPI(10), ScaleDPI(14)
}

func popWorkArea() popRect {
	var r popRect
	ok, _, _ := procPopSystemParametersInfoW.Call(0x30, 0, uintptr(unsafe.Pointer(&r)), 0) // SPI_GETWORKAREA
	if ok == 0 || r.Right <= r.Left {
		sw, sh := ScreenSize()
		r = popRect{0, 0, int32(sw), int32(sh)}
	}
	return r
}

func popCreate(m PopupMsg, inGame bool) bool {
	// En fazla 3 kart: en eskisini hemen kaldır.
	for len(pop.wins) >= popMax {
		popDestroy(pop.wins[0])
	}
	w, h, _, _ := popSize()
	const exStyle = 0x8 | 0x80 | 0x08000000 | 0x80000 // TOPMOST | TOOLWINDOW | NOACTIVATE | LAYERED
	hwnd, _, _ := procCreateWindowExW.Call(exStyle, uintptr(unsafe.Pointer(pop.cls)), uintptr(unsafe.Pointer(ptr("SaveHarbor"))),
		0x80000000, 0, 0, uintptr(w), uintptr(h), 0, 0, moduleHandle(), 0) // WS_POPUP
	if hwnd == 0 {
		return false
	}
	hold := popHold
	if inGame {
		hold = popHoldGame
	}
	pw := &popWin{hwnd: hwnd, m: m, shownAt: time.Now(), born: time.Now(), hold: hold, maxLife: popMaxLife, hotBtn: -1}
	if !m.Deadline.IsZero() {
		if left := time.Until(m.Deadline); left > 0 {
			pw.hold, pw.maxLife = left, left
		} else {
			pw.hold, pw.maxLife = time.Second, time.Second
		}
	}
	pop.wins = append(pop.wins, pw)
	pop.byHwnd[hwnd] = pw
	procPopSetLayeredWindowAttributes.Call(hwnd, 0, 0, 2) // LWA_ALPHA, başta görünmez
	// CD Projekt havası: sağ üst köşesi kesik kart. Liman temasında yuvarlak köşeli kart (0.9.6).
	var rgn uintptr
	if r := int32(ScaleDPI(14)); curPopColors().Rounded {
		rgn, _, _ = procCreateRoundRectRgn.Call(0, 0, uintptr(w)+1, uintptr(h)+1, uintptr(r), uintptr(r))
	} else {
		c := r
		pts := []point{{0, 0}, {int32(w) - c, 0}, {int32(w), c}, {int32(w), int32(h)}, {0, int32(h)}}
		rgn, _, _ = procPopCreatePolygonRgn.Call(uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)), 2) // WINDING
	}
	if rgn != 0 {
		procPopSetWindowRgn.Call(hwnd, rgn, 0) // bölgenin sahibi artık pencere
	}
	popLayout()
	procShowWindow.Call(hwnd, 4)                                                      // SW_SHOWNOACTIVATE
	procSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x0001|0x0002|0x0010|0x0040) // TOPMOST, NOSIZE|NOMOVE|NOACTIVATE|SHOWWINDOW
	pw.fast = false
	popAnim(pw, true)
	return true
}

// popLayout kartları sağ alttan yukarı doğru dizer (en yenisi en altta).
func popLayout() {
	w, h, gap, margin := popSize()
	wa := popWorkArea()
	x := int(wa.Right) - margin - w
	n := len(pop.wins)
	for i, pw := range pop.wins {
		fromBottom := n - 1 - i
		y := int(wa.Bottom) - margin - h - fromBottom*(h+gap)
		procSetWindowPos.Call(pw.hwnd, ^uintptr(0), uintptr(x), uintptr(y), 0, 0, 0x0001|0x0010) // NOSIZE|NOACTIVATE
	}
}

func popDestroy(pw *popWin) {
	procPopKillTimer.Call(pw.hwnd, popTimerAnim)
	delete(pop.byHwnd, pw.hwnd)
	for i, x := range pop.wins {
		if x == pw {
			pop.wins = append(pop.wins[:i], pop.wins[i+1:]...)
			break
		}
	}
	procPopDestroyWindow.Call(pw.hwnd)
	popLayout()
}

func popTick(pw *popWin) {
	switch pw.phase {
	case 0:
		pw.alpha += 32
		if pw.alpha >= 245 {
			pw.alpha, pw.phase, pw.shownAt = 245, 1, time.Now()
			popAnim(pw, false) // dururken saniyede 5 kez bakmak yeter (oyunda gereksiz uyanma olmasın)
		}
	case 1:
		if (!pw.hover && time.Since(pw.shownAt) > pw.hold) || time.Since(pw.born) > pw.maxLife {
			pw.phase = 2
			popAnim(pw, true)
		}
		if !pw.m.Deadline.IsZero() {
			procPopInvalidateRect.Call(pw.hwnd, 0, 0) // geri sayım çizgisi
		}
		return
	case 2:
		pw.alpha -= 22
		if pw.alpha <= 0 {
			popDestroy(pw)
			return
		}
	}
	procPopSetLayeredWindowAttributes.Call(pw.hwnd, 0, uintptr(pw.alpha), 2)
}

func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

// PopupColors bildirim kartlarının renkleri (0xRRGGBB). Tema değişince SetPopupColors ile değişir (0.9.6).
type PopupColors struct {
	Accent, Second, Bg, BgHover, Border, Avatar, Kicker, Title, Body, Button, ButtonText uint32
	Rounded                                                                              bool // Liman: yuvarlak köşe, kesik köşe yok
}

// ClassicPopupColors klasik (kırmızı-siyah) tema.
var ClassicPopupColors = PopupColors{Accent: 0xe4202a, Second: 0x3ec8ff, Bg: 0x131317, BgHover: 0x1b1b22, Border: 0x34323c,
	Avatar: 0x26252d, Kicker: 0x5c5a66, Title: 0xf4f2f7, Body: 0xc4c2cc, Button: 0x26252d, ButtonText: 0xe6e4ec}

var (
	popColorsMu sync.Mutex
	popColors   = ClassicPopupColors
)

// SetPopupColors bundan sonra çizilen kartların renklerini ayarlar.
func SetPopupColors(c PopupColors) {
	popColorsMu.Lock()
	popColors = c
	popColorsMu.Unlock()
}

func curPopColors() PopupColors {
	popColorsMu.Lock()
	defer popColorsMu.Unlock()
	return popColors
}

func cref(c uint32) uintptr { return uintptr(RGB(c)) }

// lighten rengi beyaza doğru açar (taşma olmadan).
func lighten(c uint32, n uint32) uint32 {
	ch := func(v uint32) uint32 { return min(v+n, 0xff) }
	return ch(c>>16&0xff)<<16 | ch(c>>8&0xff)<<8 | ch(c&0xff)
}

func popAccent(kind string, pc PopupColors) uintptr {
	switch kind {
	case "game":
		return rgb(0x8e, 0xe3, 0x5a) // oyunda yeşili
	case "request", "accepted":
		return cref(pc.Second)
	case "info", "later":
		return rgb(0xb0, 0xae, 0xb8)
	}
	return cref(pc.Accent) // SaveHarbor'un vurgu rengi (klasikte kırmızı)
}

func popFont(px, weight int) uintptr {
	f, _, _ := procPopCreateFontW.Call(uintptr(int64(-ScaleDPI(px))), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1, 0, 0, 5, 0, uintptr(unsafe.Pointer(ptr("Bahnschrift")))) // DEFAULT_CHARSET, CLEARTYPE_QUALITY
	return f
}

func popText(dc uintptr, s string, r popRect, color uintptr, font uintptr, flags uintptr) {
	if s == "" {
		return
	}
	old, _, _ := procPopSelectObject.Call(dc, font)
	procPopSetTextColor.Call(dc, color)
	u, _ := syscall.UTF16FromString(s)
	procPopDrawTextW.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&r)), flags)
	procPopSelectObject.Call(dc, old)
}

func popFill(dc uintptr, r popRect, color uintptr) {
	b, _, _ := procPopCreateSolidBrush.Call(color)
	procPopFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
	procPopDeleteObject.Call(b)
}

func popPaintWin(pw *popWin) {
	var ps popPaint
	hdc, _, _ := procPopBeginPaint.Call(pw.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procPopEndPaint.Call(pw.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	w, h, _, _ := popSize()
	// Titremesin diye önce bellekte çiz, sonra tek seferde kopyala.
	dc, _, _ := procPopCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procPopCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	oldBmp, _, _ := procPopSelectObject.Call(dc, bmp)
	defer func() {
		procPopBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), dc, 0, 0, 0x00CC0020) // SRCCOPY
		procPopSelectObject.Call(dc, oldBmp)
		procPopDeleteObject.Call(bmp)
		procPopDeleteDC.Call(dc)
	}()

	W, H := int32(w), int32(h)
	pc := curPopColors()
	accent := popAccent(pw.m.Kind, pc)
	bg := cref(pc.Bg)
	if pw.hover {
		bg = cref(pc.BgHover)
	}
	popFill(dc, popRect{0, 0, W, H}, bg)
	popFill(dc, popRect{0, 0, int32(ScaleDPI(4)), H}, accent) // soldaki renk çizgisi

	// İnce çerçeve (klasikte kesik köşeyle; Liman'da köşeleri Windows yuvarlar).
	c := int32(ScaleDPI(14))
	if pc.Rounded {
		c = 0
	}
	pen, _, _ := procPopCreatePen.Call(0, 1, cref(pc.Border))
	oldPen, _, _ := procPopSelectObject.Call(dc, pen)
	if pc.Rounded {
		r := int32(ScaleDPI(14))
		hollow, _, _ := procGetStockObject.Call(5) // NULL_BRUSH
		ob, _, _ := procPopSelectObject.Call(dc, hollow)
		procRoundRect.Call(dc, 0, 0, uintptr(W), uintptr(H), uintptr(r), uintptr(r))
		procPopSelectObject.Call(dc, ob)
	} else {
		pts := []point{{0, 0}, {W - c - 1, 0}, {W - 1, c}, {W - 1, H - 1}, {0, H - 1}, {0, 0}}
		procPopPolyline.Call(dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	}
	procPopSelectObject.Call(dc, oldPen)
	procPopDeleteObject.Call(pen)

	procPopSetBkMode.Call(dc, 1) // TRANSPARENT

	// Yuvarlak avatar (baş harfler).
	d := int32(ScaleDPI(46))
	ax, ay := int32(ScaleDPI(18)), (H-d)/2
	ab, _, _ := procPopCreateSolidBrush.Call(cref(pc.Avatar))
	ring, _, _ := procPopCreatePen.Call(0, uintptr(ScaleDPI(2)), accent)
	ob, _, _ := procPopSelectObject.Call(dc, ab)
	op, _, _ := procPopSelectObject.Call(dc, ring)
	procPopEllipse.Call(dc, uintptr(ax), uintptr(ay), uintptr(ax+d), uintptr(ay+d))
	procPopSelectObject.Call(dc, ob)
	procPopSelectObject.Call(dc, op)
	procPopDeleteObject.Call(ab)
	procPopDeleteObject.Call(ring)

	fIni, fKick, fTitle, fBody := popFont(16, 700), popFont(10, 600), popFont(15, 700), popFont(13, 400)
	defer func() {
		for _, f := range []uintptr{fIni, fKick, fTitle, fBody} {
			procPopDeleteObject.Call(f)
		}
	}()
	const (
		dtCenter   = 0x1
		dtVCenter  = 0x4
		dtWordBrk  = 0x10
		dtSingle   = 0x20
		dtNoPrefix = 0x800
		dtEditCtl  = 0x2000
		dtEndEll   = 0x8000
	)
	popText(dc, pw.m.Initials, popRect{ax, ay, ax + d, ay + d}, cref(pc.Title), fIni, dtCenter|dtVCenter|dtSingle|dtNoPrefix)

	tx := ax + d + int32(ScaleDPI(14))
	right := W - int32(ScaleDPI(16))
	y := int32(ScaleDPI(11))
	kicker := pw.m.Kicker
	if pw.m.n > 1 && pw.m.Kind == "message" {
		kicker += fmt.Sprintf(" · %d", pw.m.n)
	}
	popText(dc, kicker, popRect{tx, y, right - int32(ScaleDPI(70)), y + int32(ScaleDPI(14))}, accent, fKick, dtSingle|dtEndEll|dtNoPrefix)
	popText(dc, "SAVEHARBOR", popRect{right - int32(ScaleDPI(70)), y, right, y + int32(ScaleDPI(14))}, cref(pc.Kicker), fKick, dtSingle|dtNoPrefix|0x2) // DT_RIGHT
	y += int32(ScaleDPI(16))
	popText(dc, pw.m.Title, popRect{tx, y, right, y + int32(ScaleDPI(20))}, cref(pc.Title), fTitle, dtSingle|dtEndEll|dtNoPrefix)
	y += int32(ScaleDPI(21))
	bodyColor := cref(pc.Body)
	if pw.m.Kind == "game" {
		bodyColor = accent
	}
	bodyRight := right
	if len(pw.m.Actions) > 0 {
		bodyRight = right - int32(ScaleDPI(84*len(pw.m.Actions)))
	}
	popText(dc, pw.m.Text, popRect{tx, y, bodyRight, H - int32(ScaleDPI(8))}, bodyColor, fBody, dtWordBrk|dtEditCtl|dtEndEll|dtNoPrefix)

	// Düğmeler (sağ alt): sağdan sola, birincil en sağda.
	pw.btns = pw.btns[:0]
	bw, bh := int32(ScaleDPI(76)), int32(ScaleDPI(26))
	bx := right
	by := H - bh - int32(ScaleDPI(12))
	rects := make([]popRect, len(pw.m.Actions))
	for i := len(pw.m.Actions) - 1; i >= 0; i-- {
		rects[i] = popRect{bx - bw, by, bx, by + bh}
		bx -= bw + int32(ScaleDPI(8))
	}
	for i, a := range pw.m.Actions {
		r := rects[i]
		fill, text := pc.Button, pc.ButtonText
		if a.Primary {
			fill, text = RGB(uint32(accent)), 0xffffff // accent COLORREF -> 0xRRGGBB
		}
		if pw.hotBtn == i {
			fill = lighten(fill, 0x10)
		}
		popFill(dc, r, cref(fill))
		popText(dc, a.Label, r, cref(text), fKick, dtCenter|dtVCenter|dtSingle|dtNoPrefix)
		pw.btns = append(pw.btns, r)
	}
	// Geri sayım çizgisi (davetin kalan süresi).
	if !pw.m.Deadline.IsZero() {
		total := pw.m.Deadline.Sub(pw.born).Seconds()
		left := time.Until(pw.m.Deadline).Seconds()
		if total > 0 && left > 0 {
			popFill(dc, popRect{0, H - int32(ScaleDPI(3)), int32(float64(W) * left / total), H}, accent)
		}
	}
}

func popHitBtn(pw *popWin, lp uintptr) int {
	x, y := int32(int16(lp&0xFFFF)), int32(int16((lp>>16)&0xFFFF))
	for i, r := range pw.btns {
		if x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom {
			return i
		}
	}
	return -1
}

func popProc(hwnd, msg, wp, lp uintptr) uintptr {
	if hwnd == pop.host && hwnd != 0 {
		switch msg {
		case popWake:
			popDrain()
			return 0
		case 0x0113: // WM_TIMER
			if wp == popTimerHeld {
				popFlushHeld()
			}
			return 0
		}
	}
	if pw := pop.byHwnd[hwnd]; pw != nil {
		switch msg {
		case 0x0113: // WM_TIMER
			if wp == popTimerAnim {
				popTick(pw)
			}
			return 0
		case 0x000F: // WM_PAINT
			popPaintWin(pw)
			return 0
		case 0x0014: // WM_ERASEBKGND
			return 1
		case 0x0021: // WM_MOUSEACTIVATE: tıklayınca oyunun odağını çalma
			return 3 // MA_NOACTIVATE
		case 0x0200: // WM_MOUSEMOVE
			if hb := popHitBtn(pw, lp); !pw.hover || hb != pw.hotBtn {
				pw.hover, pw.hotBtn = true, hb
				procPopInvalidateRect.Call(hwnd, 0, 0)
			}
			if !pw.tracked {
				t := popTrack{DwFlags: 0x2, HwndTrack: hwnd} // TME_LEAVE
				t.CbSize = uint32(unsafe.Sizeof(t))
				procPopTrackMouseEvent.Call(uintptr(unsafe.Pointer(&t)))
				pw.tracked = true
			}
			if pw.phase == 2 && time.Since(pw.born) < popMaxLife { // kaybolurken üstüne gelindi: geri getir
				pw.phase = 0
				popAnim(pw, true)
			}
			return 0
		case 0x02A3: // WM_MOUSELEAVE
			pw.hover, pw.tracked, pw.hotBtn = false, false, -1
			if pw.m.Deadline.IsZero() {
				pw.shownAt = time.Now().Add(-pw.hold + 2500*time.Millisecond) // çıktıktan 2,5 sn sonra kaybolsun
			} // süreli kart (davet) süresi bitene kadar durur (0.8.1: fare üstünden geçince 2,5 sn'de kayboluyordu)
			procPopInvalidateRect.Call(hwnd, 0, 0)
			return 0
		case 0x0202: // WM_LBUTTONUP: aç
			if i := popHitBtn(pw, lp); i >= 0 && i < len(pw.m.Actions) {
				if f := pw.m.Actions[i].Do; f != nil {
					go f()
				}
				popDestroy(pw)
				return 0
			}
			if pw.m.Kind == "later" { // zaten "sonra açılacak" dedi
				popDestroy(pw)
				return 0
			}
			if FullscreenBusy() || ForegroundFullscreen() {
				// Önde tam ekran oyun/video var: SaveHarbor'u öne getirmek oyunu küçültür. Getirme.
				if f := pw.m.OnLater; f != nil {
					go f()
				}
				pw.m.Kind, pw.m.Kicker, pw.m.n = "later", i18n.T("SO YOUR GAME ISN'T MINIMIZED"), 0
				pw.m.Text = i18n.T("This will be waiting for you when you open SaveHarbor.")
				pw.phase, pw.shownAt, pw.hold = 1, time.Now(), 3*time.Second
				popAnim(pw, false)
				procPopSetLayeredWindowAttributes.Call(hwnd, 0, 245, 2)
				pw.alpha = 245
				procPopInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			if f := pw.m.OnClick; f != nil {
				go f()
			}
			popDestroy(pw)
			return 0
		case 0x0205: // WM_RBUTTONUP: kapat
			popDestroy(pw)
			return 0
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}
