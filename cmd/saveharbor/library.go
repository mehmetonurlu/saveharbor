package main

// How the library is built (0.9.3, reworked in 0.9.5).
//
// "auto": every game the scan finds goes straight into the library (the behaviour before 0.9.3).
// "manual": found games wait under "Add game" and only the ones the user ticks go in.
// "": never chosen (installs updated from before 0.9.5): the app asks once, and the setup wizard asks
// on new installs and on updates.
//
// Choosing "manual" over a library that was built automatically sets the current games aside
// (dataFile.Shelved) instead of deleting them: they wait in the same "Add game" list with their play
// time, save locations, backups and Drive folder, and come back intact when added again. Favorites,
// games added by hand and games that are running stay in the library.

import (
	"os"
	"path/filepath"
	"strings"
)

// keepOnReset is the game clearly the user's own pick, so it stays when the library is started over?
func keepOnReset(g *Game) bool {
	return g.Favorite || g.Source == "manual"
}

// setLibraryModeLocked switches the library mode; a.mu is held (or the app is still loading).
// reset: with "manual", set the current games aside so the user picks their library from scratch.
// Switching to "auto" brings the games that were set aside back. Returns how many games were set aside.
func (a *App) setLibraryModeLocked(m string, reset bool) int {
	if m != "auto" && m != "manual" {
		return 0
	}
	a.data.Settings.LibraryMode = m
	a.touch()
	n := 0
	switch m {
	case "manual":
		if !reset {
			return 0
		}
		for id, g := range a.data.Games {
			if keepOnReset(g) {
				continue
			}
			if _, run := a.running[id]; run {
				continue
			}
			if a.data.Shelved == nil {
				a.data.Shelved = map[string]*Game{}
			}
			a.data.Shelved[id] = g
			delete(a.data.Games, id)
			n++
		}
	case "auto":
		a.unshelveAllLocked()
	}
	return n
}

// setLibraryMode is setLibraryModeLocked for the API; it saves and, for "auto", scans so that the
// games waiting in the list go into the library.
func (a *App) setLibraryMode(m string, reset bool) int {
	a.mu.Lock()
	n := a.setLibraryModeLocked(m, reset)
	a.mu.Unlock()
	a.save()
	if m == "auto" {
		go a.scan()
	}
	return n
}

// unshelveAllLocked puts every game that was set aside back in the library (a.mu held).
func (a *App) unshelveAllLocked() {
	for id, g := range a.data.Shelved {
		if _, in := a.data.Games[id]; !in {
			a.data.Games[id] = g
		}
		delete(a.data.Shelved, id)
		a.touch()
	}
}

// initLibraryMode applies the library choice made in the setup wizard (library-mode.txt).
// A user who picks "I'll build my library myself" over an automatic library starts from scratch;
// one whose library was already built by hand keeps it.
func (a *App) initLibraryMode() {
	b, err := os.ReadFile(a.path("library-mode.txt"))
	if err != nil {
		return
	}
	if m := strings.TrimSpace(string(b)); m == "auto" || m == "manual" {
		if a.data.Games == nil {
			a.data.Games = map[string]*Game{}
		}
		a.setLibraryModeLocked(m, m == "manual" && a.data.Settings.LibraryMode != "manual")
		a.dirty = true
	}
	os.Remove(a.path("library-mode.txt"))
}

// shelvedGame a game that was set aside is still wanted in the list: its folder is still there
// and the user didn't remove it from SaveHarbor meanwhile.
func shelvedGame(g *Game) bool {
	return g.InstallDir != "" && isDir(g.InstallDir)
}

// cleanName strips trademark signs from a display name.
func cleanName(s string) string {
	return strings.TrimSpace(strings.NewReplacer("™", "", "®", "").Replace(s))
}

// shelvedFound the games set aside, as found-list entries (a.mu held).
func (a *App) shelvedFoundLocked() []FoundGame {
	var out []FoundGame
	for id, g := range a.data.Shelved {
		if _, in := a.data.Games[id]; in || !shelvedGame(g) {
			continue
		}
		out = append(out, FoundGame{ID: id, Name: cleanName(g.Name), Store: g.Store, Dir: filepath.Clean(g.InstallDir), MCLauncher: g.MCLauncher,
			PlaySeconds: g.PlaySeconds, Saves: !g.LastBackupAt.IsZero() || g.CloudCount > 0, Favorite: g.Favorite})
	}
	return out
}
