// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package gdrive: Google hesabıyla giriş (OAuth 2.0, masaüstü/PKCE) ve Google Drive v3 işlemleri.
// Sadece "drive.file" izni kullanılır: SaveHarbor yalnızca kendi oluşturduğu dosyaları görebilir.
package gdrive

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"saveharbor/internal/i18n"
)

const (
	// Scope: profil için openid/email/profile (hassas olmayan izinler) + sadece SaveHarbor'un
	// kendi oluşturduğu dosyalar için drive.file. Hiçbiri Google doğrulaması gerektirmez.
	Scope       = "openid email profile https://www.googleapis.com/auth/drive.file"
	DriveScope  = "https://www.googleapis.com/auth/drive.file"
	userInfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
	authURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	tokenURL    = "https://oauth2.googleapis.com/token"
	apiBase     = "https://www.googleapis.com/drive/v3"
	uploadBase  = "https://www.googleapis.com/upload/drive/v3"
	FolderMime  = "application/vnd.google-apps.folder"
)

var ErrNotSignedIn = i18n.E("not signed in to a Google account")
var ErrNotConfigured = i18n.E("Google client ID isn't set up")

// ErrNoDriveScope: Google'ın izin ekranında "Google Drive" kutucuğu işaretlenmeden giriş yapılmış.
var ErrNoDriveScope = i18n.E("Google Drive access wasn't granted. Sign out, sign in again and also tick the Google Drive box on Google's permission screen")

// Token saklanan oturum bilgisi.
type Token struct {
	Access  string    `json:"access_token"`
	Refresh string    `json:"refresh_token"`
	Expiry  time.Time `json:"expiry"`
	Email   string    `json:"email,omitempty"`
	Name    string    `json:"name,omitempty"`
	Given   string    `json:"given,omitempty"`
	Photo   string    `json:"photo,omitempty"`
	Sub     string    `json:"sub,omitempty"`      // Google hesabının değişmeyen kimliği
	Scopes  string    `json:"scopes,omitempty"`   // Google'ın gerçekten verdiği izinler (boşluklu liste)
	IDToken string    `json:"id_token,omitempty"` // OpenID kimlik anahtarı (sosyal sunucu girişi için)
}

// Profile giriş yapan Google hesabının görünen bilgileri.
type Profile struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Name  string `json:"name"`
	Given string `json:"given"`
	Photo string `json:"photo"`
}

// Client Drive istemcisi.
type Client struct {
	mu           sync.Mutex
	clientID     string
	clientSecret string
	tok          *Token
	save         func(*Token) error
	HTTP         *http.Client
}

// File Drive dosyası.
type File struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	MimeType      string            `json:"mimeType"`
	SizeStr       string            `json:"size"`
	CreatedTime   time.Time         `json:"createdTime"`
	ModifiedTime  time.Time         `json:"modifiedTime"`
	AppProperties map[string]string `json:"appProperties"`
	Trashed       bool              `json:"trashed"`
	MD5           string            `json:"md5Checksum,omitempty"` // Drive'ın hesapladığı içerik özeti (0.9.1: bütünlük kontrolü)
	Parents       []string          `json:"parents,omitempty"`     // 0.9.6: sürüm/dünya klasörlerinde hangi klasörde olduğu
}

// ErrCorrupt yüklenen/indirilen dosya Drive'daki ile birebir aynı değilse döner.
var ErrCorrupt = i18n.E("the file was damaged in transfer (checksum mismatch)")

// FileMD5 yerel dosyanın MD5 özeti (Drive'ın md5Checksum alanıyla karşılaştırmak için).
func FileMD5(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (f File) Size() int64 { n, _ := strconv.ParseInt(f.SizeStr, 10, 64); return n }

// New istemci oluşturur. tok nil olabilir.
func New(tok *Token, save func(*Token) error) *Client {
	return &Client{tok: tok, save: save, HTTP: &http.Client{Timeout: 0}}
}

// SetCredentials OAuth istemci bilgilerini ayarlar.
func (c *Client) SetCredentials(id, secret string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clientID, c.clientSecret = strings.TrimSpace(id), strings.TrimSpace(secret)
}

func (c *Client) Configured() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.clientID != ""
}

func (c *Client) SignedIn() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tok != nil && c.tok.Refresh != ""
}

// Account giriş yapan kişinin bilgileri.
func (c *Client) Account() (email, name, photo string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tok == nil {
		return
	}
	return c.tok.Email, c.tok.Name, c.tok.Photo
}

// DriveGranted Drive izni gerçekten verilmiş mi? (Eski sürümden kalan, izin bilgisi
// saklanmamış girişler için true kabul edilir; yanlışsa ilk Drive isteği zaten söyler.)
func (c *Client) DriveGranted() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tok == nil {
		return false
	}
	if c.tok.Scopes == "" {
		return true
	}
	for _, s := range strings.Fields(c.tok.Scopes) {
		if s == DriveScope || s == "https://www.googleapis.com/auth/drive" {
			return true
		}
	}
	return false
}

// Profile giriş yapan hesabın kayıtlı profil bilgisi.
func (c *Client) Profile() Profile {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tok == nil {
		return Profile{}
	}
	return Profile{Sub: c.tok.Sub, Email: c.tok.Email, Name: c.tok.Name, Given: c.tok.Given, Photo: c.tok.Photo}
}

// RefreshProfile Google'dan ad, e-posta ve fotoğrafı yeniden çeker.
// Önce OpenID userinfo denenir; eski sürümde (sadece drive.file izniyle) giriş yapanlar için Drive "about" yedektir.
func (c *Client) RefreshProfile(ctx context.Context) (Profile, error) {
	u, err := c.userInfo(ctx)
	if err != nil || u.Email == "" {
		u2, err2 := c.about(ctx)
		if err2 != nil {
			if err != nil {
				return Profile{}, err
			}
			return Profile{}, err2
		}
		u.Email, u.Photo = u2.Email, u2.Photo
		if u.Name == "" {
			u.Name = u2.Name
		}
	}
	c.mu.Lock()
	if c.tok != nil {
		if u.Email != "" {
			c.tok.Email = u.Email
		}
		if u.Name != "" {
			c.tok.Name = u.Name
		}
		if u.Given != "" {
			c.tok.Given = u.Given
		}
		if u.Photo != "" {
			c.tok.Photo = u.Photo
		}
		if u.Sub != "" {
			c.tok.Sub = u.Sub
		}
	}
	c.mu.Unlock()
	c.persist()
	return c.Profile(), nil
}

func (c *Client) Logout() {
	c.mu.Lock()
	tok := c.tok
	c.tok = nil
	save := c.save
	c.mu.Unlock()
	if tok != nil && tok.Refresh != "" {
		go func() { // Google tarafında da iptal et (en iyi çaba)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "POST", "https://oauth2.googleapis.com/revoke?token="+url.QueryEscape(tok.Refresh), nil)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if r, err := http.DefaultClient.Do(req); err == nil {
				r.Body.Close()
			}
		}()
	}
	if save != nil {
		_ = save(nil)
	}
}

func randString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

const pageTpl = `<!doctype html><html lang="%s"><head><meta charset="utf-8"><title>SaveHarbor</title>
<style>body{margin:0;height:100vh;display:grid;place-items:center;background:#0b0b0d;color:#ece9e4;font-family:Bahnschrift,'Segoe UI',sans-serif}
.c{border:1px solid #2a2a30;border-left:4px solid %s;padding:36px 44px;max-width:520px;background:#121216}
h1{margin:0 0 10px;font-size:22px;letter-spacing:.12em;text-transform:uppercase}p{color:#9a9aa3;line-height:1.5;margin:0}</style></head>
<body><div class="c"><h1>%s</h1><p>%s</p></div></body></html>`

// Login tarayıcıda Google girişini açar ve dönüşü bekler.
func (c *Client) Login(ctx context.Context, openURL func(string) error) error {
	c.mu.Lock()
	id, secret := c.clientID, c.clientSecret
	c.mu.Unlock()
	if id == "" {
		return ErrNotConfigured
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	redirect := fmt.Sprintf("http://127.0.0.1:%d/", port)
	verifier := randString(48)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state := randString(16)

	q := url.Values{}
	q.Set("client_id", id)
	q.Set("redirect_uri", redirect)
	q.Set("response_type", "code")
	q.Set("scope", Scope)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")

	type result struct {
		code string
		err  error
	}
	ch := make(chan result, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		qs := r.URL.Query()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if qs.Get("state") != state {
			// Google'dan gelmeyen bir istek (tarayıcının ön yüklemesi, başka bir sekme…): sayfayı göster
			// ama girişi bitirme; asıl dönüş hâlâ gelebilir.
			fmt.Fprintf(w, pageTpl, i18n.Lang(), "#e4202a", html.EscapeString(i18n.T("Sign-in couldn't be completed")), html.EscapeString(i18n.T("security check failed (state)")))
			return
		}
		var res result
		switch {
		case qs.Get("error") != "":
			res.err = i18n.Errf("Google sign-in was cancelled: %s", qs.Get("error"))
		case qs.Get("code") == "":
			res.err = i18n.E("Google sent no authorization code")
		default:
			res.code = qs.Get("code")
		}
		if res.err != nil {
			fmt.Fprintf(w, pageTpl, i18n.Lang(), "#e4202a", html.EscapeString(i18n.T("Sign-in couldn't be completed")), html.EscapeString(res.err.Error()))
		} else {
			fmt.Fprintf(w, pageTpl, i18n.Lang(), "#e4202a", html.EscapeString(i18n.T("Your Google account is connected")), html.EscapeString(i18n.T("You can close this tab and go back to SaveHarbor. Your save files will now be backed up to your Google Drive.")))
		}
		select {
		case ch <- res:
		default:
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()

	if err := openURL(authURL + "?" + q.Encode()); err != nil {
		return err
	}
	var res result
	select {
	case res = <-ch:
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(5 * time.Minute):
		return i18n.E("Google sign-in timed out")
	}
	if res.err != nil {
		return res.err
	}
	form := url.Values{}
	form.Set("code", res.code)
	form.Set("client_id", id)
	if secret != "" {
		form.Set("client_secret", secret)
	}
	form.Set("redirect_uri", redirect)
	form.Set("grant_type", "authorization_code")
	form.Set("code_verifier", verifier)
	tok, err := c.tokenRequest(ctx, form)
	if err != nil {
		return err
	}
	if tok.Refresh == "" {
		return i18n.E("Google didn't provide a refresh token")
	}
	c.mu.Lock()
	c.tok = tok
	c.mu.Unlock()
	// Google'ın ayrıntılı izin ekranında kutucuklar tek tek kaldırılabiliyor. Drive izni
	// verilmediyse girişi yine kabul et (profil oluşsun) ama arayüz bunu açıkça göstersin.
	_, _ = c.RefreshProfile(ctx) // profil bilgisi gelmezse de giriş geçerli
	c.persist()
	return nil
}

func (c *Client) persist() {
	c.mu.Lock()
	save := c.save
	var cp *Token
	if c.tok != nil {
		t := *c.tok
		cp = &t
	}
	c.mu.Unlock()
	if save != nil {
		_ = save(cp)
	}
}

type tokenResp struct {
	IDToken   string `json:"id_token"`
	Scope     string `json:"scope"`
	Access    string `json:"access_token"`
	ExpiresIn int    `json:"expires_in"`
	Refresh   string `json:"refresh_token"`
	Error     string `json:"error"`
	ErrorDesc string `json:"error_description"`
}

func (c *Client) tokenRequest(ctx context.Context, form url.Values) (*Token, error) {
	req, _ := http.NewRequestWithContext(ctx, "POST", tokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var tr tokenResp
	_ = json.NewDecoder(resp.Body).Decode(&tr)
	if resp.StatusCode != 200 || tr.Access == "" {
		if tr.Error == "invalid_grant" {
			return nil, ErrNotSignedIn
		}
		msg := tr.ErrorDesc
		if msg == "" {
			msg = tr.Error
		}
		if msg == "" {
			msg = resp.Status
		}
		return nil, i18n.Errf("Google token error: %s", msg)
	}
	return &Token{Access: tr.Access, Refresh: tr.Refresh, Scopes: tr.Scope, IDToken: tr.IDToken, Expiry: time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)}, nil
}

func (c *Client) accessToken(ctx context.Context, force bool) (string, error) {
	c.mu.Lock()
	tok := c.tok
	id, secret := c.clientID, c.clientSecret
	c.mu.Unlock()
	if tok == nil || tok.Refresh == "" {
		return "", ErrNotSignedIn
	}
	if !force && tok.Access != "" && time.Until(tok.Expiry) > time.Minute {
		return tok.Access, nil
	}
	if id == "" {
		return "", ErrNotConfigured
	}
	form := url.Values{}
	form.Set("client_id", id)
	if secret != "" {
		form.Set("client_secret", secret)
	}
	form.Set("refresh_token", tok.Refresh)
	form.Set("grant_type", "refresh_token")
	nt, err := c.tokenRequest(ctx, form)
	if err == ErrNotSignedIn {
		c.mu.Lock()
		c.tok = nil
		c.mu.Unlock()
		c.persist()
		return "", ErrNotSignedIn
	}
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	if c.tok != nil {
		c.tok.Access, c.tok.Expiry = nt.Access, nt.Expiry
		if nt.Refresh != "" {
			c.tok.Refresh = nt.Refresh
		}
		if nt.Scopes != "" {
			c.tok.Scopes = nt.Scopes
		}
		if nt.IDToken != "" {
			c.tok.IDToken = nt.IDToken
		}
	}
	c.mu.Unlock()
	c.persist()
	return nt.Access, nil
}

// AuthTokens geçerli erişim anahtarı ve (varsa) OpenID kimlik anahtarı. Sosyal sunucuya
// (Firebase) aynı Google hesabıyla girmek için kullanılır.
func (c *Client) AuthTokens(ctx context.Context) (string, string, error) {
	at, err := c.accessToken(ctx, false)
	if err != nil {
		return "", "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tok == nil {
		return "", "", ErrNotSignedIn
	}
	idt := c.tok.IDToken
	if time.Until(c.tok.Expiry) < time.Minute {
		idt = ""
	}
	return at, idt, nil
}

type apiError struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// StatusError API'den dönen HTTP hata kodu.
type StatusError struct {
	Code int
	Msg  string
}

func (e *StatusError) Error() string {
	return i18n.Tf("Google Drive error (%d): %s", e.Code, e.Msg)
}

// IsNotFound 404 mü?
func IsNotFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code == 404
}

func (c *Client) do(ctx context.Context, method, u string, body []byte, hdr map[string]string) (*http.Response, error) {
	for attempt := 0; attempt < 2; attempt++ {
		at, err := c.accessToken(ctx, attempt > 0)
		if err != nil {
			return nil, err
		}
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, rd)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+at)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == 401 && attempt == 0 {
			resp.Body.Close()
			continue
		}
		if resp.StatusCode >= 300 {
			defer resp.Body.Close()
			var ae apiError
			_ = json.NewDecoder(resp.Body).Decode(&ae)
			msg := ae.Error.Message
			if msg == "" {
				msg = resp.Status
			}
			isDrive := strings.HasPrefix(u, apiBase) || strings.HasPrefix(u, uploadBase)
			if isDrive && resp.StatusCode == 403 && strings.Contains(strings.ToLower(msg), "insufficient authentication scopes") {
				c.mu.Lock()
				if c.tok != nil {
					c.tok.Scopes = "openid" // Drive izni yok: arayüz uyarısı görünsün
				}
				c.mu.Unlock()
				c.persist()
				return nil, ErrNoDriveScope
			}
			return nil, &StatusError{resp.StatusCode, msg}
		}
		return resp, nil
	}
	return nil, ErrNotSignedIn
}

func (c *Client) getJSON(ctx context.Context, u string, out any) error {
	resp, err := c.do(ctx, "GET", u, nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(out)
}

type user struct{ Email, Name, Given, Photo, Sub string }

func (c *Client) userInfo(ctx context.Context) (user, error) {
	var u struct {
		Sub     string `json:"sub"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Given   string `json:"given_name"`
		Picture string `json:"picture"`
	}
	err := c.getJSON(ctx, userInfoURL, &u)
	return user{Email: u.Email, Name: u.Name, Given: u.Given, Photo: u.Picture, Sub: u.Sub}, err
}

func (c *Client) about(ctx context.Context) (user, error) {
	var a struct {
		User struct {
			DisplayName  string `json:"displayName"`
			EmailAddress string `json:"emailAddress"`
			PhotoLink    string `json:"photoLink"`
		} `json:"user"`
	}
	err := c.getJSON(ctx, apiBase+"/about?fields=user(displayName,emailAddress,photoLink)", &a)
	return user{Email: a.User.EmailAddress, Name: a.User.DisplayName, Photo: a.User.PhotoLink}, err
}

func qEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s)
}

const fileFields = "id,name,mimeType,size,md5Checksum,createdTime,modifiedTime,appProperties,trashed,parents"

// Search Drive sorgusu çalıştırır.
func (c *Client) Search(ctx context.Context, q, orderBy string) ([]File, error) {
	var all []File
	pageToken := ""
	for page := 0; page < 10; page++ {
		v := url.Values{}
		v.Set("q", q)
		v.Set("fields", "nextPageToken,files("+fileFields+")")
		v.Set("pageSize", "200")
		v.Set("spaces", "drive")
		if orderBy != "" {
			v.Set("orderBy", orderBy)
		}
		if pageToken != "" {
			v.Set("pageToken", pageToken)
		}
		var r struct {
			Files         []File `json:"files"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := c.getJSON(ctx, apiBase+"/files?"+v.Encode(), &r); err != nil {
			return nil, err
		}
		all = append(all, r.Files...)
		if r.NextPageToken == "" {
			break
		}
		pageToken = r.NextPageToken
	}
	return all, nil
}

// FindFolder isim veya appProperty ile klasör bulur. parent "" ise "root".
func (c *Client) FindFolder(ctx context.Context, name, parent string, propKey, propVal string) (*File, error) {
	if parent == "" {
		parent = "root"
	}
	base := fmt.Sprintf("mimeType = '%s' and trashed = false and '%s' in parents", FolderMime, qEscape(parent))
	if propKey != "" && propVal != "" {
		fs, err := c.Search(ctx, base+fmt.Sprintf(" and appProperties has { key='%s' and value='%s' }", qEscape(propKey), qEscape(propVal)), "createdTime")
		if err != nil {
			return nil, err
		}
		if len(fs) > 0 {
			return &fs[0], nil
		}
	}
	if name == "" {
		return nil, nil
	}
	fs, err := c.Search(ctx, base+fmt.Sprintf(" and name = '%s'", qEscape(name)), "createdTime")
	if err != nil {
		return nil, err
	}
	if len(fs) > 0 {
		return &fs[0], nil
	}
	return nil, nil
}

// CreateFolder klasör oluşturur.
func (c *Client) CreateFolder(ctx context.Context, name, parent string, props map[string]string) (*File, error) {
	if parent == "" {
		parent = "root"
	}
	meta := map[string]any{"name": name, "mimeType": FolderMime, "parents": []string{parent}}
	if len(props) > 0 {
		meta["appProperties"] = props
	}
	b, _ := json.Marshal(meta)
	resp, err := c.do(ctx, "POST", apiBase+"/files?fields="+fileFields, b, map[string]string{"Content-Type": "application/json; charset=UTF-8"})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var f File
	return &f, json.NewDecoder(resp.Body).Decode(&f)
}

// List klasördeki (çöp kutusunda olmayan) dosyaları yeniden eskiye listeler.
func (c *Client) List(ctx context.Context, folderID string) ([]File, error) {
	q := fmt.Sprintf("'%s' in parents and trashed = false and mimeType != '%s'", qEscape(folderID), FolderMime)
	return c.Search(ctx, q, "createdTime desc")
}

// Upload yerel dosyayı (tek parça, kesintisiz "resumable" oturumla) yükler.
func (c *Client) Upload(ctx context.Context, folderID, name, localPath, mime string, props map[string]string) (*File, error) {
	st, err := os.Stat(localPath)
	if err != nil {
		return nil, err
	}
	meta := map[string]any{"name": name, "parents": []string{folderID}, "mimeType": mime}
	if len(props) > 0 {
		meta["appProperties"] = props
	}
	mb, _ := json.Marshal(meta)
	resp, err := c.do(ctx, "POST", uploadBase+"/files?uploadType=resumable&fields="+fileFields, mb, map[string]string{
		"Content-Type":            "application/json; charset=UTF-8",
		"X-Upload-Content-Type":   mime,
		"X-Upload-Content-Length": strconv.FormatInt(st.Size(), 10),
	})
	if err != nil {
		return nil, err
	}
	loc := resp.Header.Get("Location")
	resp.Body.Close()
	if loc == "" {
		return nil, i18n.E("couldn't open a Drive upload session")
	}
	f, err := os.Open(localPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	req, _ := http.NewRequestWithContext(ctx, "PUT", loc, f)
	req.ContentLength = st.Size()
	req.Header.Set("Content-Type", mime)
	r2, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer r2.Body.Close()
	if r2.StatusCode >= 300 {
		var ae apiError
		_ = json.NewDecoder(r2.Body).Decode(&ae)
		return nil, &StatusError{r2.StatusCode, ae.Error.Message}
	}
	var out File
	if err := json.NewDecoder(r2.Body).Decode(&out); err != nil {
		return nil, err
	}
	// Bütünlük: Drive'a ulaşan dosya yereldekiyle birebir aynı mı? Değilse yarım/bozuk yükleme
	// "yedek" gibi durmasın: çöpe at ve hata dön (bir sonraki denemede yeniden yüklenir).
	if sum, err := FileMD5(localPath); err == nil && out.ID != "" {
		if (out.MD5 != "" && !strings.EqualFold(out.MD5, sum)) || (out.SizeStr != "" && out.Size() != st.Size()) {
			_ = c.Trash(ctx, out.ID)
			return nil, ErrCorrupt
		}
	}
	return &out, nil
}

// DownloadVerified dosyayı indirir ve Drive'daki özetle (MD5, boyut) karşılaştırır.
// Tutmazsa indirilen dosya silinir ve ErrCorrupt döner.
func (c *Client) DownloadVerified(ctx context.Context, fileID, dst string) (*File, error) {
	meta, err := c.Get(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if err := c.Download(ctx, fileID, dst); err != nil {
		return meta, err
	}
	st, err := os.Stat(dst)
	if err != nil {
		return meta, err
	}
	if meta.SizeStr != "" && meta.Size() != st.Size() {
		os.Remove(dst)
		return meta, ErrCorrupt
	}
	if meta.MD5 != "" {
		if sum, err := FileMD5(dst); err != nil || !strings.EqualFold(sum, meta.MD5) {
			os.Remove(dst)
			return meta, ErrCorrupt
		}
	}
	return meta, nil
}

// Download dosyayı indirir.
func (c *Client) Download(ctx context.Context, fileID, dst string) error {
	resp, err := c.do(ctx, "GET", apiBase+"/files/"+url.PathEscape(fileID)+"?alt=media", nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, resp.Body)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	os.Remove(dst)
	return os.Rename(tmp, dst)
}

// Trash dosyayı çöp kutusuna taşır (30 gün içinde geri alınabilir).
func (c *Client) Trash(ctx context.Context, fileID string) error {
	resp, err := c.do(ctx, "PATCH", apiBase+"/files/"+url.PathEscape(fileID), []byte(`{"trashed":true}`), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// ListIn verilen klasörlerin doğrudan içindekileri tek sorguda (en fazla 40 klasörlük gruplarla) listeler.
// folders true ise sadece klasörler, false ise sadece dosyalar.
func (c *Client) ListIn(ctx context.Context, parents []string, folders bool) ([]File, error) {
	var all []File
	for len(parents) > 0 {
		n := len(parents)
		if n > 40 {
			n = 40
		}
		var or []string
		for _, p := range parents[:n] {
			or = append(or, fmt.Sprintf("'%s' in parents", qEscape(p)))
		}
		parents = parents[n:]
		op := "!="
		if folders {
			op = "="
		}
		q := fmt.Sprintf("trashed = false and mimeType %s '%s' and (%s)", op, FolderMime, strings.Join(or, " or "))
		fs, err := c.Search(ctx, q, "createdTime desc")
		if err != nil {
			return nil, err
		}
		all = append(all, fs...)
	}
	return all, nil
}

// FindByName SaveHarbor'un oluşturduğu (çöpte olmayan) dosyalar arasında adı tam bu olanları bulur.
func (c *Client) FindByName(ctx context.Context, name string) ([]File, error) {
	return c.Search(ctx, fmt.Sprintf("trashed = false and mimeType != '%s' and name = '%s'", FolderMime, qEscape(name)), "")
}

// SetProps dosyanın appProperties değerlerini günceller (verilmeyenler olduğu gibi kalır; "" olan silinir).
func (c *Client) SetProps(ctx context.Context, fileID string, props map[string]string) error {
	p := map[string]any{}
	for k, v := range props {
		if v == "" {
			p[k] = nil
		} else {
			p[k] = v
		}
	}
	b, _ := json.Marshal(map[string]any{"appProperties": p})
	resp, err := c.do(ctx, "PATCH", apiBase+"/files/"+url.PathEscape(fileID), b, map[string]string{"Content-Type": "application/json; charset=UTF-8"})
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// Quota Drive depolama alanı (bayt). Limit 0 ise sınırsız.
type Quota struct {
	Limit int64
	Usage int64
}

// StorageQuota hesabın Drive alanını okur.
func (c *Client) StorageQuota(ctx context.Context) (Quota, error) {
	var r struct {
		StorageQuota struct {
			Limit string `json:"limit"`
			Usage string `json:"usage"`
		} `json:"storageQuota"`
	}
	if err := c.getJSON(ctx, apiBase+"/about?fields=storageQuota", &r); err != nil {
		return Quota{}, err
	}
	var q Quota
	q.Limit, _ = strconv.ParseInt(r.StorageQuota.Limit, 10, 64)
	q.Usage, _ = strconv.ParseInt(r.StorageQuota.Usage, 10, 64)
	return q, nil
}

// Rename dosya/klasör adını değiştirir.
func (c *Client) Rename(ctx context.Context, fileID, name string) error {
	b, _ := json.Marshal(map[string]string{"name": name})
	resp, err := c.do(ctx, "PATCH", apiBase+"/files/"+url.PathEscape(fileID), b, map[string]string{"Content-Type": "application/json; charset=UTF-8"})
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// FetchBytes herkese açık bir adresi (ör. profil fotoğrafı) en fazla max bayt indirir.
func (c *Client) FetchBytes(ctx context.Context, u string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, i18n.Errf("download error: %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, max))
}

// Get tek dosya bilgisi.
func (c *Client) Get(ctx context.Context, fileID string) (*File, error) {
	var f File
	err := c.getJSON(ctx, apiBase+"/files/"+url.PathEscape(fileID)+"?fields="+fileFields, &f)
	return &f, err
}
