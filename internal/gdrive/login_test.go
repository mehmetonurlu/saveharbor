// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package gdrive

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// fakeGoogle token uç noktasını taklit eder; diğer her istek 404 (profil bilgisi gelmez, giriş yine geçerli).
type fakeGoogle struct{}

func (fakeGoogle) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.String() == tokenURL {
		body := `{"access_token":"at","refresh_token":"rt","expires_in":3600,"scope":"openid email profile https://www.googleapis.com/auth/drive.file"}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
	}
	return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}, Request: r}, nil
}

// Google'dan gelmeyen (state'i tutmayan) bir istek girişi bozmamalı ve hata metni sayfaya kaçışsız yazılmamalı.
func TestLoginIgnoresStrayCallback(t *testing.T) {
	c := New(nil, nil)
	c.HTTP = &http.Client{Transport: fakeGoogle{}}
	c.SetCredentials("id", "")
	open := func(auth string) error {
		u, err := url.Parse(auth)
		if err != nil {
			return err
		}
		q := u.Query()
		redirect, state := q.Get("redirect_uri"), q.Get("state")
		go func() {
			// önce tarayıcının ön yüklemesi gibi state'siz bir istek, sonra sahte state ile zararlı bir hata
			for _, s := range []string{"", "?state=wrong&error=%3Cscript%3Ex%3C%2Fscript%3E"} {
				resp, err := http.Get(redirect + s)
				if err != nil {
					t.Error(err)
					return
				}
				b, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if strings.Contains(string(b), "<script>") {
					t.Error("callback page wrote unescaped input")
				}
			}
			resp, err := http.Get(redirect + "?state=" + url.QueryEscape(state) + "&code=abc")
			if err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Login(ctx, open); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if !c.SignedIn() {
		t.Fatal("not signed in")
	}
}
