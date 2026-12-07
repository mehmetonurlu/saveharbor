// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

// Package steammeta: oyun bilgisi ve görsellerini Steam mağazasının herkese açık uç noktalarından çeker.
// Oyun Steam'den alınmamış olsa bile (GOG, bağımsız) aynı oyunun mağaza sayfası bilgi kaynağı olarak kullanılır.
package steammeta

import (
	"context"
	"encoding/json"

	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"saveharbor/internal/i18n"
)

var client = &http.Client{Timeout: 20 * time.Second}

const ua = "SaveHarbor/0.1 (+personal game launcher)"

// SearchItem arama sonucu.
type SearchItem struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Image string `json:"tiny_image"`
}

// Details oyun detayları.
type Details struct {
	AppID       int      `json:"appId"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Developers  []string `json:"developers"`
	Publishers  []string `json:"publishers"`
	Genres      []string `json:"genres"`
	Release     string   `json:"release"`
	Header      string   `json:"header"`
	Website     string   `json:"website"`
	Metacritic  int      `json:"metacritic"`
}

func get(ctx context.Context, u string, out any) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept-Language", "tr-TR,tr;q=0.9,en;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("steam: %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Search Steam mağazasında oyun arar.
func Search(ctx context.Context, term string) ([]SearchItem, error) {
	var r struct {
		Items []SearchItem `json:"items"`
	}
	u := "https://store.steampowered.com/api/storesearch/?l=turkish&cc=TR&term=" + url.QueryEscape(term)
	if err := get(ctx, u, &r); err != nil {
		return nil, err
	}
	var out []SearchItem
	for _, it := range r.Items {
		if it.Type == "" || it.Type == "app" {
			out = append(out, it)
		}
	}
	return out, nil
}

// AppDetails oyun detaylarını getirir.
func AppDetails(ctx context.Context, appid int) (*Details, error) {
	var r map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			Name        string   `json:"name"`
			Short       string   `json:"short_description"`
			Developers  []string `json:"developers"`
			Publishers  []string `json:"publishers"`
			HeaderImage string   `json:"header_image"`
			Website     string   `json:"website"`
			Genres      []struct {
				Description string `json:"description"`
			} `json:"genres"`
			Release struct {
				Date string `json:"date"`
			} `json:"release_date"`
			Metacritic struct {
				Score int `json:"score"`
			} `json:"metacritic"`
		} `json:"data"`
	}
	u := fmt.Sprintf("https://store.steampowered.com/api/appdetails?appids=%d&l=turkish&cc=TR", appid)
	if err := get(ctx, u, &r); err != nil {
		return nil, err
	}
	d, ok := r[strconv.Itoa(appid)]
	if !ok || !d.Success {
		return nil, i18n.E("steam: game not found")
	}
	out := &Details{
		AppID: appid, Name: d.Data.Name, Description: html2text(d.Data.Short),
		Developers: d.Data.Developers, Publishers: d.Data.Publishers,
		Release: d.Data.Release.Date, Header: d.Data.HeaderImage, Website: d.Data.Website,
		Metacritic: d.Data.Metacritic.Score,
	}
	for _, g := range d.Data.Genres {
		out.Genres = append(out.Genres, g.Description)
	}
	return out, nil
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

func html2text(s string) string {
	s = tagRe.ReplaceAllString(s, "")
	r := strings.NewReplacer("&quot;", `"`, "&amp;", "&", "&#39;", "'", "&lt;", "<", "&gt;", ">", "&nbsp;", " ")
	return strings.TrimSpace(r.Replace(s))
}

// ImageURLs görsel adayları (önce yüksek çözünürlük).
func ImageURLs(appid int, kind string) []string {
	hosts := []string{"https://shared.akamai.steamstatic.com/store_item_assets/steam/apps", "https://cdn.akamai.steamstatic.com/steam/apps"}
	var files []string
	switch kind {
	case "cover":
		files = []string{"library_600x900_2x.jpg", "library_600x900.jpg"}
	case "hero":
		files = []string{"library_hero.jpg"}
	case "logo":
		files = []string{"logo.png"}
	case "header":
		files = []string{"header.jpg"}
	}
	var out []string
	for _, f := range files {
		for _, h := range hosts {
			out = append(out, fmt.Sprintf("%s/%d/%s", h, appid, f))
		}
	}
	return out
}

// DownloadFirst listedeki ilk çalışan görseli indirir.
func DownloadFirst(ctx context.Context, urls []string, dst string) error {
	var last error = i18n.E("image not found")
	for _, u := range urls {
		req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
		req.Header.Set("User-Agent", ua)
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		ct := resp.Header.Get("Content-Type")
		if resp.StatusCode != 200 || !strings.HasPrefix(ct, "image/") {
			resp.Body.Close()
			last = fmt.Errorf("%s: %s", u, resp.Status)
			continue
		}
		tmp := dst + ".part"
		f, err := os.Create(tmp)
		if err != nil {
			resp.Body.Close()
			return err
		}
		n, err := io.Copy(f, io.LimitReader(resp.Body, 30<<20))
		resp.Body.Close()
		f.Close()
		if err != nil || n < 1024 {
			os.Remove(tmp)
			last = i18n.E("couldn't download the image")
			continue
		}
		os.Remove(dst)
		return os.Rename(tmp, dst)
	}
	return last
}

// ---------------------------------------------------------------- isim eşleştirme

var bracketRe = regexp.MustCompile(`[\(\[\{][^\)\]\}]*[\)\]\}]`)
var editionRe = regexp.MustCompile(`(?i)\b(gog|galaxy|edition|goty|game of the year|definitive|complete|enhanced|remastered|director'?s cut|ultimate|deluxe)\b`)

// CleanName arama için ismi sadeleştirir.
func CleanName(s string) string {
	s = strings.NewReplacer("™", "", "®", "", "©", "", "_", " ").Replace(s)
	s = bracketRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "- GOG"))
	return strings.Join(strings.Fields(s), " ")
}

func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func lev(a, b []rune) int {
	if len(a) == 0 {
		return len(b)
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// Similarity iki isim arasında 0..1 benzerlik.
func Similarity(a, b string) float64 {
	na, nb := norm(a), norm(b)
	if na == "" || nb == "" {
		return 0
	}
	if na == nb {
		return 1
	}
	ea, eb := norm(editionRe.ReplaceAllString(a, "")), norm(editionRe.ReplaceAllString(b, ""))
	if ea != "" && ea == eb {
		return 0.95
	}
	ra, rb := []rune(na), []rune(nb)
	d := lev(ra, rb)
	m := max(len(ra), len(rb))
	return 1 - float64(d)/float64(m)
}

// BestMatch arama sonuçlarından en iyisini seçer.
func BestMatch(items []SearchItem, names ...string) (SearchItem, float64) {
	var best SearchItem
	bestScore := 0.0
	for i, it := range items {
		for _, n := range names {
			s := Similarity(it.Name, n)
			s -= float64(i) * 0.005 // Steam sıralamasına küçük öncelik
			if s > bestScore {
				best, bestScore = it, s
			}
		}
	}
	return best, bestScore
}

// StoreAssets mağazanın güncel görsel adreslerini getirir (yeni oyunlarda dosya adları karma içerir,
// eski sabit adresler 404 verir). Başarısız olursa boş döner; çağıran eski adreslere düşer.
func StoreAssets(ctx context.Context, appid int) map[string][]string {
	input := fmt.Sprintf(`{"ids":[{"appid":%d}],"context":{"language":"english","country_code":"US"},"data_request":{"include_assets":true}}`, appid)
	u := "https://api.steampowered.com/IStoreBrowseService/GetItems/v1/?input_json=" + url.QueryEscape(input)
	var r struct {
		Response struct {
			StoreItems []struct {
				Assets map[string]any `json:"assets"`
			} `json:"store_items"`
		} `json:"response"`
	}
	out := map[string][]string{}
	if err := get(ctx, u, &r); err != nil || len(r.Response.StoreItems) == 0 {
		return out
	}
	assets := r.Response.StoreItems[0].Assets
	format, _ := assets["asset_url_format"].(string)
	if format == "" {
		return out
	}
	add := func(kind string, names ...string) {
		for _, n := range names {
			if f, ok := assets[n].(string); ok && f != "" {
				out[kind] = append(out[kind], "https://shared.akamai.steamstatic.com/store_item_assets/"+strings.Replace(format, "${FILENAME}", f, 1))
			}
		}
	}
	add("cover", "library_capsule_2x", "library_capsule")
	add("hero", "library_hero_2x", "library_hero")
	add("logo", "library_logo_2x", "library_logo")
	add("header", "header")
	return out
}
