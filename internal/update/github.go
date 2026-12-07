// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package update

import (
	"context"
	"encoding/json"

	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"saveharbor/internal/i18n"
)

// Source güncellemelerin geldiği GitHub deposu.
type Source struct {
	Repo    string // "mehmetonurlu/saveharbor"
	WebBase string // https://github.com (testte sahte sunucu)
	APIBase string // https://api.github.com
	Client  *http.Client
	Agent   string // User-Agent ("SaveHarbor/0.7.0")
}

// NewSource gerçek GitHub için kaynak.
func NewSource(repo, agent string) *Source {
	return &Source{Repo: repo, WebBase: "https://github.com", APIBase: "https://api.github.com",
		Client: &http.Client{Timeout: 30 * time.Second}, Agent: agent}
}

// ErrNoRelease depoda henüz yayınlanmış sürüm yok.
var ErrNoRelease = i18n.E("no version released yet")

func (s *Source) req(ctx context.Context, method, u string) (*http.Request, error) {
	r, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return nil, err
	}
	if s.Agent != "" {
		r.Header.Set("User-Agent", s.Agent)
	}
	return r, nil
}

// LatestTag en son sürümün etiketini bulur. Önce github.com'daki ".../releases/latest"
// yönlendirmesine bakar (çok küçük bir istek, API sınırına takılmaz); olmazsa API'ye sorar.
func (s *Source) LatestTag(ctx context.Context) (string, error) {
	nr := *s.Client
	nr.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	r, err := s.req(ctx, "HEAD", s.WebBase+"/"+s.Repo+"/releases/latest")
	if err == nil {
		resp, err2 := nr.Do(r)
		if err2 == nil {
			resp.Body.Close()
			if resp.StatusCode == 404 {
				return "", ErrNoRelease
			}
			if loc := resp.Header.Get("Location"); resp.StatusCode/100 == 3 && loc != "" {
				if u, perr := url.Parse(loc); perr == nil {
					p := strings.TrimSuffix(u.Path, "/")
					if strings.Contains(p, "/releases/tag/") {
						tag, _ := url.PathUnescape(path.Base(p))
						if tag != "" {
							return tag, nil
						}
					}
					if strings.HasSuffix(p, "/releases") { // yönlendirme listeye gidiyorsa sürüm yok
						return "", ErrNoRelease
					}
				}
			}
		}
	}
	rel, err := s.apiRelease(ctx, "latest")
	if err != nil {
		return "", err
	}
	return rel.TagName, nil
}

type ghAsset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Body        string    `json:"body"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt string    `json:"published_at"`
	HTMLURL     string    `json:"html_url"`
	Assets      []ghAsset `json:"assets"`
}

func (s *Source) apiRelease(ctx context.Context, which string) (*ghRelease, error) {
	u := s.APIBase + "/repos/" + s.Repo + "/releases/"
	if which == "latest" {
		u += "latest"
	} else {
		u += "tags/" + url.PathEscape(which)
	}
	r, err := s.req(ctx, "GET", u)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Accept", "application/vnd.github+json")
	resp, err := s.Client.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, ErrNoRelease
	}
	if resp.StatusCode == 403 || resp.StatusCode == 429 {
		return nil, i18n.E("GitHub was asked too often just now; will try again a bit later")
	}
	if resp.StatusCode != 200 {
		return nil, i18n.Errf("GitHub answered: %s", resp.Status)
	}
	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// Release bir sürümün notlarını ve dosyalarını getirir.
func (s *Source) Release(ctx context.Context, tag string) (*Release, error) {
	gr, err := s.apiRelease(ctx, tag)
	if err != nil {
		return nil, err
	}
	if gr.Draft {
		return nil, ErrNoRelease
	}
	ver := Normalize(gr.TagName)
	if ver == "" {
		return nil, i18n.Errf("couldn't understand the version tag: %q (should look like v0.7.1)", gr.TagName)
	}
	notes, urgent := ParseNotes(gr.Body)
	rel := &Release{Version: ver, Tag: gr.TagName, Notes: notes, Urgent: urgent, Published: gr.PublishedAt, PageURL: gr.HTMLURL}
	want := strings.ToLower(AssetName(ver))
	for _, a := range gr.Assets {
		n := strings.ToLower(a.Name)
		switch {
		case n == want:
			rel.AssetName, rel.AssetURL, rel.Size = a.Name, a.URL, a.Size
		case n == want+".sig":
			rel.SigURL = a.URL
		}
	}
	if rel.AssetURL == "" { // ad biraz farklıysa: tek "-Guncelleme.zip" dosyasını kabul et
		for _, a := range gr.Assets {
			if strings.HasSuffix(strings.ToLower(a.Name), "-guncelleme.zip") {
				rel.AssetName, rel.AssetURL, rel.Size = a.Name, a.URL, a.Size
				for _, b := range gr.Assets {
					if strings.EqualFold(b.Name, a.Name+".sig") {
						rel.SigURL = b.URL
					}
				}
				break
			}
		}
	}
	if rel.AssetURL == "" {
		return nil, i18n.Errf("version v%s has no %s file", ver, AssetName(ver))
	}
	if rel.SigURL == "" {
		return nil, i18n.Errf("version v%s has no signature file (.sig)", ver)
	}
	return rel, nil
}

// Fetch küçük bir dosyayı (imza) belleğe indirir.
func (s *Source) Fetch(ctx context.Context, u string, limit int64) ([]byte, error) {
	r, err := s.req(ctx, "GET", u)
	if err != nil {
		return nil, err
	}
	resp, err := s.Client.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, i18n.Errf("download failed: %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// Download büyük dosyayı diske indirir; progress(indirilen, toplam) arada çağrılır.
func (s *Source) Download(ctx context.Context, u, dst string, size int64, progress func(done, total int64)) error {
	r, err := s.req(ctx, "GET", u)
	if err != nil {
		return err
	}
	c := *s.Client
	c.Timeout = 0 // büyük dosya: süreyi ctx belirler
	resp, err := c.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return i18n.Errf("download failed: %s", resp.Status)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = size
	}
	const maxSize = 500 << 20
	if total > maxSize {
		return i18n.E("the update file is unexpectedly large")
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	buf := make([]byte, 64<<10)
	var done int64
	last := time.Now()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmp)
				return werr
			}
			done += int64(n)
			if done > maxSize {
				f.Close()
				os.Remove(tmp)
				return i18n.E("the update file is unexpectedly large")
			}
			if progress != nil && time.Since(last) > 200*time.Millisecond {
				progress(done, total)
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmp)
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if size > 0 && done != size {
		os.Remove(tmp)
		return i18n.E("the download was incomplete")
	}
	if progress != nil {
		progress(done, total)
	}
	os.Remove(dst)
	return os.Rename(tmp, dst)
}
