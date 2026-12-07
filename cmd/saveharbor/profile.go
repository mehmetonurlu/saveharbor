// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"saveharbor/internal/i18n"
)

// Google ile giriş yapınca SaveHarbor profili kendiliğinden oluşur: ad, e-posta ve profil
// fotoğrafı Google hesabından gelir, ayrıca bir kayıt ya da şifre yoktur. Aynı hesapla tekrar
// girildiğinde aynı profil kaldığı yerden devam eder; farklı bir hesapla girilirse yeni profil
// açılır ve save'ler o hesabın Drive'ına gider.

var photoSizeRe = regexp.MustCompile(`=s\d+(-c)?$`)

func (a *App) avatarPath() string { return a.path("avatar.img") }

// sameAccount kayıtlı profil ile giriş yapan hesap aynı kişi mi?
func sameAccount(p *UserProfile, sub, email string) bool {
	if p == nil {
		return false
	}
	if p.Sub != "" && sub != "" {
		return p.Sub == sub
	}
	return email != "" && strings.EqualFold(p.Email, email)
}

// syncProfile Google hesabından profili oluşturur ya da günceller.
// login=true ise bu bir yeni giriştir (giriş sayısı ve tarihi güncellenir).
func (a *App) syncProfile(ctx context.Context, login bool) {
	gp, err := a.drive.RefreshProfile(ctx)
	if err != nil {
		gp = a.drive.Profile() // internet yoksa son bilinen bilgiler
	}
	if gp.Email == "" && gp.Sub == "" {
		return
	}
	now := time.Now()
	created, switched := false, false
	a.mu.Lock()
	old := a.data.Profile
	var p *UserProfile
	if sameAccount(old, gp.Sub, gp.Email) {
		p = old
	} else {
		p = &UserProfile{Created: now}
		created = true
		os.Remove(a.avatarPath()) // önceki hesabın fotoğrafı kalmasın
		if old != nil {
			switched = true
			// Başka bir Google hesabı: Drive klasör kimlikleri eski hesaba aitti.
			a.data.Settings.DriveRootID = ""
			for _, g := range a.data.Games {
				g.DriveFolderID = ""
				g.CloudCount, g.CloudLatest, g.CloudChecked = 0, time.Time{}, time.Time{}
				g.LastUploadAt = time.Time{}
				if g.LastBackupFile != "" {
					g.PendingUpload = true // son yerel yedek yeni hesabın Drive'ına da gitsin
				}
			}
		}
		a.data.Profile = p
	}
	if gp.Sub != "" {
		p.Sub = gp.Sub
	}
	if gp.Email != "" {
		p.Email = gp.Email
	}
	if gp.Name != "" {
		p.Name = gp.Name
	}
	if gp.Given != "" {
		p.Given = gp.Given
	}
	if p.Name == "" {
		p.Name = strings.SplitN(p.Email, "@", 2)[0]
	}
	if login || p.Logins == 0 {
		p.LastLogin = now
		p.Logins++
	}
	// PhotoRev 1e9'dan küçükse eski sürümün sıra numarasıdır: önbellek karışmasın diye yeniden indir.
	needPhoto := gp.Photo != "" && (gp.Photo != p.PhotoURL || p.PhotoRev < 1_000_000_000 || !isFile(a.avatarPath()))
	photoURL := gp.Photo
	first, email := p.Given, p.Email
	if first == "" {
		if f := strings.Fields(p.Name); len(f) > 0 {
			first = f[0]
		}
	}
	a.touch()
	a.mu.Unlock()

	if needPhoto {
		big := photoSizeRe.ReplaceAllString(photoURL, "=s256-c")
		b, err := a.drive.FetchBytes(ctx, big, 4<<20)
		if err != nil && big != photoURL {
			b, err = a.drive.FetchBytes(ctx, photoURL, 4<<20)
		}
		if err == nil && len(b) > 0 && strings.HasPrefix(http.DetectContentType(b), "image/") {
			if os.WriteFile(a.avatarPath(), b, 0o644) == nil {
				a.mu.Lock()
				if a.data.Profile != nil {
					a.data.Profile.PhotoURL = photoURL
					// Her fotoğraf için yeni bir adres: pencere eski fotoğrafı önbellekten göstermesin.
					a.data.Profile.PhotoRev = int(time.Now().Unix())
				}
				a.touch()
				a.mu.Unlock()
			}
		}
	}
	a.save()

	hello := i18n.T("Welcome")
	if first != "" {
		hello += " " + first
	}
	switch {
	case created && switched:
		a.emit("cloud", "", i18n.Tf("New profile created: %s. Your saves will now be backed up to this account's Drive.", email))
	case created:
		a.emit("cloud", "", hello+i18n.T("! Your profile was created automatically from your Google account."))
	case login:
		a.emit("cloud", "", i18n.Tf("Welcome back%s. Your Google account is connected.", strings.TrimPrefix(hello, i18n.T("Welcome"))))
	}
	if login && !a.drive.DriveGranted() {
		a.emit("error", "", i18n.T("Google Drive access wasn't granted, so saves can't be uploaded to Drive. On the Profile page, click \"Grant Drive access\" and tick the Google Drive box on the permission screen."))
	}
}

// profileView arayüze giden profil (sadece giriş yapılmışken).
func (a *App) profileView() *UserProfile {
	if !a.drive.SignedIn() {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.data.Profile == nil {
		return nil
	}
	cp := *a.data.Profile
	return &cp
}

func (a *App) hAvatar(w http.ResponseWriter, r *http.Request) {
	f, err := os.Open(a.avatarPath())
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	_, _ = f.Seek(0, 0)
	w.Header().Set("Content-Type", http.DetectContentType(head[:n]))
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = io.Copy(w, f)
}
