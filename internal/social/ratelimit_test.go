// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package social

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestSpamBurstAndLadder(t *testing.T) {
	var st spamState
	now := time.Unix(1_000_000, 0)
	burst := func() (time.Time, bool) {
		for i := 0; i < sendBurst; i++ {
			if u, _ := st.check(now, fmt.Sprint("msg ", i)); !u.IsZero() {
				t.Fatalf("message %d should be allowed", i+1)
			}
			now = now.Add(100 * time.Millisecond)
		}
		return st.check(now, "one too many")
	}
	for i, want := range penalties {
		u, started := burst()
		if !started || u.Sub(now) != want {
			t.Fatalf("step %d: got %v started=%v, want %v", i, u.Sub(now), started, want)
		}
		// Ceza sürerken deneme reddedilir ama basamak büyümez.
		if u2, s2 := st.check(now.Add(time.Second), "again"); s2 || !u2.Equal(u) {
			t.Fatal("retry during the penalty changed it")
		}
		now = u
	}
	// En üst basamakta kalır.
	if u, _ := burst(); u.Sub(now) != 24*time.Hour {
		t.Fatal("ladder should stay at 24 h")
	}
}

func TestSpamResetsAfterQuiet(t *testing.T) {
	var st spamState
	now := time.Unix(1_000_000, 0)
	for i := 0; i <= sendBurst; i++ {
		st.check(now, fmt.Sprint(i))
	}
	if st.level != 1 {
		t.Fatal("first violation not counted")
	}
	now = st.until.Add(resetAfter + time.Second)
	for i := 0; i <= sendBurst; i++ {
		st.check(now, fmt.Sprint(i))
	}
	if st.until.Sub(now) != penalties[0] {
		t.Fatalf("ladder didn't reset: %v", st.until.Sub(now))
	}
}

func TestSpamNormalChatIsFine(t *testing.T) {
	var st spamState
	now := time.Unix(1_000_000, 0)
	// Hızlı ama doğal sohbet: her 1,5 sn'de bir mesaj, 10 dakika boyunca.
	for i := 0; i < 400; i++ {
		if u, _ := st.check(now, fmt.Sprint("line ", i)); !u.IsZero() {
			t.Fatalf("message %d was blocked", i)
		}
		now = now.Add(1500 * time.Millisecond)
	}
	// "ok" "ok" uzun aralıkla: tekrar sayılmaz.
	for i := 0; i < 5; i++ {
		if u, _ := st.check(now, "ok"); !u.IsZero() {
			t.Fatal("spaced repeats were blocked")
		}
		now = now.Add(3 * time.Minute)
	}
}

func TestSpamRepeat(t *testing.T) {
	var st spamState
	now := time.Unix(1_000_000, 0)
	st.check(now, "Buy gold")
	st.check(now.Add(2*time.Second), "buy   GOLD")
	u, started := st.check(now.Add(4*time.Second), "buy gold")
	if !started || u.IsZero() {
		t.Fatal("third identical message should be a violation")
	}
}

func TestAllowSendError(t *testing.T) {
	s := &Service{}
	now := time.Now()
	var err error
	for i := 0; i <= sendBurst && err == nil; i++ {
		err = s.allowSend(now, fmt.Sprint(i))
	}
	var m *MutedError
	if !errors.As(err, &m) || !m.New || s.MutedUntil().IsZero() {
		t.Fatalf("want MutedError, got %v", err)
	}
}

func TestCleanBio(t *testing.T) {
	ok := map[string]string{
		"  Gece   oyuncusu.\n Co-op sever  ": "Gece oyuncusu. Co-op sever",
		"":                                   "",
		"Baldur's Gate 3, 400 saat!":         "Baldur's Gate 3, 400 saat!",
	}
	for in, want := range ok {
		if got, err := CleanBio(in); err != nil || got != want {
			t.Errorf("CleanBio(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"bak: https://x.y", "www.site.com", "discord.gg/abc", "site.com/abc", string(make([]rune, 0)) + "12345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901"} {
		if _, err := CleanBio(bad); err == nil {
			t.Errorf("CleanBio(%q) should fail", bad)
		}
	}
}

func TestShowID(t *testing.T) {
	if ShowID("minecraft") != ShowID(" Minecraft ") || len(ShowID("x")) != 16 || !showIDRe.MatchString(ShowID("x")) {
		t.Fatal("ShowID")
	}
}
