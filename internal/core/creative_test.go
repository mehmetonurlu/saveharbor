// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreativeApp(t *testing.T) {
	yes := []struct{ name, pub string }{
		{"Adobe Photoshop 2024", ""}, {"Blender", ""}, {"Blender 4.2", "Blender Foundation"},
		{"Autodesk AutoCAD 2025 - English", "Autodesk"}, {"Autodesk Maya 2024", ""}, {"Maya 2024", ""},
		{"Cinema 4D 2024", "Maxon"}, {"DaVinci Resolve", "Blackmagic Design"}, {"REAPER (x64)", "Cockos Incorporated"},
		{"Wallpaper Engine", ""}, {"Aseprite", ""}, {"Houdini Indie", ""}, {"SketchUp 2023", "Trimble, Inc."},
		{"FL Studio 21", "Image-Line"}, {"Krita (x64) 5.2.2", "Krita Foundation"}, {"3DMark", ""},
		{"Substance 3D Painter 2024", ""}, {"Unity Hub 3.7.0", "Unity Technologies Inc."}, {"Anything", "Adobe Inc."},
		{"Unity", ""}, {"Resolve 18", ""},
	}
	for _, c := range yes {
		if !CreativeApp(c.name, c.pub) {
			t.Errorf("%q / %q should be creative software", c.name, c.pub)
		}
	}
	no := []struct{ name, pub string }{
		{"Reaper - Tale of a Pale Swordsman", ""}, {"Audition Online", ""}, {"Fallout: New Vegas", "Bethesda Softworks"},
		{"Mayan Death Robots", ""}, {"Cyberpunk 2077", "CD PROJEKT RED"}, {"Unity of Command II", ""},
		{"Hollow Knight", "Team Cherry"}, {"Baldur's Gate 3", "Larian Studios"}, {"Star Citizen", "Cloud Imperium Games"},
		{"Driver: San Francisco", "Ubisoft"}, {"Rhino Rumble", ""}, {"Blackmagic Shooter", ""},
	}
	for _, c := range no {
		if CreativeApp(c.name, c.pub) {
			t.Errorf("%q / %q is a game, not creative software", c.name, c.pub)
		}
	}
}

func TestCreativeDir(t *testing.T) {
	root := t.TempDir()
	mk := func(rel string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("x"), 0o644)
	}
	mk("Blender/blender.exe")
	mk("Photoshop/Photoshop.exe")
	mk("Cubase/Cubase13.exe")
	mk("Resolve/Resolve.exe")
	mk("Game/bin/x64/Game.exe")
	mk("Vegas/FalloutNV.exe")
	// 0.9.2: oyunlarla çakışan kısa exe adları ancak üreticinin klasöründe sayılır
	mk("Joygame/Audition/Audition.exe")
	mk("Games/Unity/Unity.exe")
	mk("Adobe/Adobe Audition 2024/Adobe Audition.exe")
	mk("Adobe/Audition CC/Audition.exe")
	mk("Autodesk/Maya2024/bin/maya.exe")
	mk("Blackmagic Design/DaVinci Resolve/Resolve.exe")
	mk("Unity/Hub/Editor/2022.3.1f1/Editor/Unity.exe")
	for _, d := range []string{"Blender", "Photoshop", "Cubase", "Adobe/Adobe Audition 2024", "Adobe/Audition CC", "Autodesk/Maya2024", "Blackmagic Design/DaVinci Resolve", "Unity/Hub/Editor/2022.3.1f1"} {
		if !CreativeDir(filepath.Join(root, d)) {
			t.Errorf("%s should be detected as creative software", d)
		}
	}
	for _, d := range []string{"Game", "Vegas", "Missing", "Joygame/Audition", "Games/Unity"} {
		if CreativeDir(filepath.Join(root, d)) {
			t.Errorf("%s is not creative software", d)
		}
	}
}
