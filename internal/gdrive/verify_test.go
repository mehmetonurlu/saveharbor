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
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeDrive: yükleme oturumu açar, PUT'ta verilen md5'i döndürür; indirmede verilen içeriği verir.
type fakeDrive struct {
	md5     string
	content string
	trashed bool
}

func (f *fakeDrive) RoundTrip(r *http.Request) (*http.Response, error) {
	resp := func(code int, body string, h http.Header) (*http.Response, error) {
		if h == nil {
			h = http.Header{}
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: h, Request: r}, nil
	}
	switch {
	case r.Method == "POST" && strings.Contains(r.URL.Path, "/upload/"):
		return resp(200, "{}", http.Header{"Location": {"https://upload.example/session"}})
	case r.Method == "PUT":
		b, _ := io.ReadAll(r.Body)
		return resp(200, `{"id":"F1","name":"x.zip","size":"`+itoa(len(b))+`","md5Checksum":"`+f.md5+`"}`, nil)
	case r.Method == "PATCH":
		f.trashed = true
		return resp(200, "{}", nil)
	case r.Method == "GET" && r.URL.Query().Get("alt") == "media":
		return resp(200, f.content, nil)
	case r.Method == "GET":
		return resp(200, `{"id":"F1","name":"x.zip","size":"`+itoa(len(f.content))+`","md5Checksum":"`+f.md5+`"}`, nil)
	}
	return resp(404, "{}", nil)
}

func itoa(n int) string { return strconv.Itoa(n) }

func newTestClient(rt http.RoundTripper) *Client {
	c := New(&Token{Access: "at", Refresh: "rt", Expiry: time.Now().Add(time.Hour), Scopes: DriveScope}, nil)
	c.HTTP = &http.Client{Transport: rt}
	return c
}

func TestUploadVerifiesChecksum(t *testing.T) {
	p := filepath.Join(t.TempDir(), "b.zip")
	_ = os.WriteFile(p, []byte("hello save"), 0o644)
	sum, _ := FileMD5(p)

	good := &fakeDrive{md5: sum}
	if _, err := newTestClient(good).Upload(context.Background(), "root", "b.zip", p, "application/zip", nil); err != nil {
		t.Fatalf("good upload: %v", err)
	}
	bad := &fakeDrive{md5: "00000000000000000000000000000000"}
	if _, err := newTestClient(bad).Upload(context.Background(), "root", "b.zip", p, "application/zip", nil); err != ErrCorrupt {
		t.Fatalf("damaged upload should fail with ErrCorrupt, got %v", err)
	}
	if !bad.trashed {
		t.Error("damaged upload should be moved to the trash")
	}
}

func TestDownloadVerified(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	_ = os.WriteFile(src, []byte("cloud save"), 0o644)
	sum, _ := FileMD5(src)
	dst := filepath.Join(dir, "dst.zip")
	if _, err := newTestClient(&fakeDrive{md5: sum, content: "cloud save"}).DownloadVerified(context.Background(), "F1", dst); err != nil {
		t.Fatalf("good download: %v", err)
	}
	if _, err := newTestClient(&fakeDrive{md5: sum, content: "cloud savX"}).DownloadVerified(context.Background(), "F1", dst); err != ErrCorrupt {
		t.Fatalf("damaged download should fail, got %v", err)
	}
	if _, err := os.Stat(dst); err == nil {
		t.Error("damaged download should be deleted")
	}
}
