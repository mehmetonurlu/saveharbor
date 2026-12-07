// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package core

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Yaratıcı/profesyonel yazılımlar (0.9.1): Adobe, Blender, Autodesk (AutoCAD, 3ds Max, Maya), Cinema 4D,
// DaVinci Resolve, müzik programları… Bunlar oyun motorlarıyla aynı DLL'leri (PhysX, FMOD, Bink, büyük .pak)
// taşıyabildiği ve Steam'de "oyun" gibi kurulabildiği için kütüphaneye düşüyordu.
//
// Üç işaretten biri yeter: ad (kelime olarak), yayıncı, ya da klasördeki tanınmış program exe'si.
// Sadece otomatik bulunan girişler elenir; kullanıcı elle eklerse kütüphanede kalır.

// creativeNames programın görünen adında kelime olarak geçerse yaratıcı yazılım sayılır.
var creativeNames = []string{
	// Adobe
	"adobe", "photoshop", "illustrator", "lightroom", "premiere pro", "premiere elements", "after effects",
	"indesign", "adobe acrobat", "acrobat reader", "media encoder", "substance 3d", "substance painter", "substance designer",
	"character animator", "creative cloud",
	// 3B / CAD
	"blender", "autodesk", "autocad", "3ds max", "fusion 360", "revit", "inventor professional",
	"cinema 4d", "maxon", "houdini indie", "houdini fx", "sidefx", "zbrush", "sketchup", "solidworks", "catia", "rhinoceros", "rhino 7", "rhino 8",
	"archicad", "lumion", "twinmotion", "enscape", "v-ray", "keyshot", "marvelous designer", "freecad", "librecad",
	"daz studio", "makehuman", "meshroom", "magicavoxel", "qgis", "matlab", "ansys", "comsol",
	"bricscad", "draftsight", "vectorworks", "chief architect", "solid edge", "onshape",
	// 2B / çizim / video / ses
	"gimp", "krita", "inkscape", "paint.net", "affinity photo", "affinity designer", "affinity publisher",
	"coreldraw", "corel painter", "clip studio paint", "medibang", "paint tool sai", "aseprite", "pixel studio",
	"davinci resolve", "vegas pro", "camtasia", "filmora", "capcut", "shotcut", "kdenlive", "openshot", "handbrake",
	"hitfilm", "avid media composer", "toon boom", "moho", "live2d", "spine pro", "spine essential",
	"audacity", "fl studio", "ableton", "cubase", "nuendo", "cockos reaper", "pro tools", "studio one", "bitwig",
	"reason studios", "lmms", "audiokinetic", "wwise", "fmod studio",
	// oyun/geliştirme araçları ve ekran/yayın programları
	"unity hub", "unity editor", "unreal engine", "unreal editor", "godot engine", "gamemaker", "rpg maker mv", "rpg maker mz",
	"rpg maker vx", "rpg maker xp", "construct 3", "wallpaper engine", "obs studio", "streamlabs", "xsplit",
	"3dmark", "pcmark", "furmark", "cinebench", "heaven benchmark", "superposition benchmark",
	"libreoffice", "openoffice", "figma", "blockbench", "vroid studio", "voicemeeter",
}

// creativePublishers kayıt defterindeki "Publisher" alanında geçerse.
var creativePublishers = []string{
	"adobe", "autodesk", "blender foundation", "maxon", "sidefx", "side effects software", "pixologic",
	"dassault syst", "robert mcneel", "graphisoft", "trimble", "bentley systems", "blackmagic design",
	"corel corporation", "serif", "image-line", "ableton", "steinberg", "avid technology", "cockos", "presonus",
	"bitwig", "chaos software", "chaos group", "luxion", "the foundry visionmongers", "allegorithmic", "mathworks",
	"the gimp team", "krita foundation", "inkscape", "audacity team", "unity technologies", "godot engine",
	"yoyo games", "magix", "techsmith", "wondershare", "toon boom", "smith micro", "celsys", "live2d",
	"esoteric software", "audiokinetic", "firelight technologies", "obs project", "wallpaper engine team",
	"ul benchmarks", "futuremark", "the document foundation", "figma", "vb-audio",
}

// creativeExes tanınmış program exe'leri (küçük harf, uzantısız). Klasörde biri varsa o klasör oyun değildir.
var creativeExes = map[string]bool{
	"photoshop": true, "illustrator": true, "afterfx": true, "adobe premiere pro": true, "premiere pro": true,
	"indesign": true, "lightroom": true, "acrobat": true, "audition": true, "adobe audition": true, "adobe media encoder": true,
	"adobe substance 3d painter": true, "adobe substance 3d designer": true, "creative cloud": true,
	"blender": true, "blender-launcher": true, "acad": true, "3dsmax": true, "maya": true, "revit": true,
	"inventor": true, "fusion360": true, "cinema 4d": true, "c4d": true, "houdini": true, "houdinifx": true,
	"zbrush": true, "sketchup": true, "sldworks": true, "rhino": true, "archicad": true, "lumion": true,
	"keyshot": true, "freecad": true, "resolve": true, "vegas": true, "vegas200": true, "vegas210": true,
	"camtasiastudio": true, "filmora": true, "capcut": true, "shotcut": true, "kdenlive": true,
	"gimp-2.10": true, "gimp-3.0": true, "krita": true, "inkscape": true, "paintdotnet": true,
	"clipstudiopaint": true, "aseprite": true, "audacity": true, "fl64": true, "fl": true, "ableton live": true,
	"cubase": true, "protools": true, "studio one": true, "bitwig studio": true,
	"unity": true, "unity hub": true, "unrealeditor": true, "ue4editor": true, "gamemaker": true,
	"rpgmv": true, "rpgmz": true, "wallpaper32": true, "wallpaper64": true, "obs64": true, "obs32": true,
	"3dmark": true, "blockbench": true, "vroidstudio": true, "matlab": true, "qgis-bin": true,
}

// creativeWeakExes oyunların da kullanabildiği kısa exe adları (0.9.2): "Audition.exe" Audition Online'ın,
// "Unity.exe"/"Vegas.exe"/"Maya.exe" bir oyunun da exe'si olabilir. Bunlar sadece klasör yolunda programın
// üreticisi ya da adı da geçiyorsa sayılır (ör. ...\Adobe\..., ...\Autodesk\Maya2024\bin).
var creativeWeakExes = map[string]bool{
	"audition": true, "acrobat": true, "maya": true, "unity": true, "rhino": true, "inventor": true, "revit": true,
	"resolve": true, "houdini": true, "vegas": true, "fl": true, "fl64": true, "c4d": true, "matlab": true,
	"gamemaker": true, "lightroom": true, "illustrator": true,
}

// creativeVendorDirs zayıf exe'lerin sayılması için klasör yolunda (küçük harf, "/" ile) aranan parçalar.
// Ürün adının kendisi (ör. "unity", "maya") tek başına yetmez: oyun klasörü de öyle adlandırılmış olabilir.
var creativeVendorDirs = []string{
	"/adobe/", "/adobe ", "/autodesk/", "/mcneel/", "/rhino 6", "/rhino 7", "/rhino 8", "/blackmagic design/",
	"/davinci resolve", "/side effects software/", "/sidefx/", "/magix/", "/vegas pro", "/sony/vegas", "/image-line/",
	"/fl studio", "/maxon/", "/maxon cinema 4d", "/mathworks/", "/matlab/", "/gamemaker studio", "/yoyo games/",
	"/unity/hub/", "/unity hub/", "/unity/editor/",
}

// creativeExact oyun adlarında da geçebilecek kısa adlar: sadece programın adı tam buysa
// (sürüm ve "(x64)" gibi ekler atılarak) sayılır. "REAPER (x64)" evet, "Reaper: Tale of a Pale Swordsman" hayır.
var creativeExact = map[string]bool{
	"reaper": true, "maya": true, "unity": true, "moho": true, "resolve": true, "rhino": true, "houdini": true,
	"inventor": true, "spine": true, "audition": true, "acrobat": true, "premiere": true, "lightworks": true,
	"natron": true, "fusion": true, "nuke": true, "mari": true, "katana": true, "modo": true, "substance": true,
}

// bareName "REAPER (x64) 7.12" -> "reaper"
func bareName(l string) string {
	for {
		if i := strings.LastIndex(l, "("); i > 0 && strings.HasSuffix(strings.TrimSpace(l), ")") {
			l = strings.TrimSpace(l[:i])
			continue
		}
		f := strings.Fields(l)
		if len(f) > 1 {
			last := f[len(f)-1]
			if strings.IndexFunc(last, func(r rune) bool { return !(unicode.IsDigit(r) || r == '.' || r == '-') }) < 0 ||
				last == "x64" || last == "x86" || last == "64-bit" || last == "32-bit" || strings.HasPrefix(last, "v") && len(last) > 1 && unicode.IsDigit(rune(last[1])) {
				l = strings.Join(f[:len(f)-1], " ")
				continue
			}
		}
		return strings.TrimSpace(l)
	}
}

// CreativeApp ad ya da yayıncı bir yaratıcı/profesyonel yazılımı mı gösteriyor?
func CreativeApp(name, publisher string) bool {
	l := strings.ToLower(strings.TrimSpace(name))
	if creativeExact[bareName(l)] {
		return true
	}
	if l != "" {
		for _, w := range creativeNames {
			if containsWordFold(l, w) {
				return true
			}
		}
	}
	p := strings.ToLower(strings.TrimSpace(publisher))
	if p != "" {
		for _, w := range creativePublishers {
			if containsWordFold(p, w) {
				return true
			}
		}
	}
	return false
}

// CreativeExe exe (yol ya da ad) tanınmış bir yaratıcı yazılım programı mı?
func CreativeExe(exe string) bool {
	n := strings.ToLower(filepath.Base(strings.ReplaceAll(exe, `\`, "/")))
	n = strings.TrimSuffix(n, ".exe")
	if creativeExes[n] {
		return true
	}
	// sürüm numaralı adlar: "Cubase13", "Cinema 4D 2024", "Ableton Live 12 Suite", "gimp-2.10"
	for _, p := range []string{"cubase", "nuendo", "ableton live", "cinema 4d", "gimp-", "vegas1", "vegas2", "houdinifx", "houdinicore"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// CreativeDir klasörde (ve bin/x64 gibi bir-iki alt klasörde) tanınmış bir yaratıcı yazılım exe'si var mı?
func CreativeDir(dir string) bool {
	if dir == "" {
		return false
	}
	vendor := false
	lp := strings.ToLower(strings.ReplaceAll(dir, `\`, "/")) + "/"
	for _, v := range creativeVendorDirs {
		if strings.Contains(lp, v) {
			vendor = true
			break
		}
	}
	check := func(d string) bool {
		entries, err := os.ReadDir(d)
		if err != nil {
			return false
		}
		for _, e := range entries {
			n := strings.ToLower(e.Name())
			if e.IsDir() || !strings.HasSuffix(n, ".exe") {
				continue
			}
			if creativeWeakExes[strings.TrimSuffix(n, ".exe")] && !vendor {
				continue // "Audition.exe" tek başına yetmez: Audition Online da bu adı kullanıyor
			}
			if CreativeExe(e.Name()) {
				return true
			}
		}
		return false
	}
	if check(dir) {
		return true
	}
	for _, sub := range []string{"bin", "Bin", "x64", filepath.Join("bin", "x64"), "Support Files", "System", "Editor"} {
		if check(filepath.Join(dir, sub)) {
			return true
		}
	}
	return false
}

// containsWordFold w, l içinde kelime olarak geçiyor mu ("maya" → "Mayan Death Robots" değil).
func containsWordFold(l, w string) bool {
	isLetter := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for from := 0; from <= len(l); {
		i := strings.Index(l[from:], w)
		if i < 0 {
			return false
		}
		i += from
		j := i + len(w)
		before, _ := utf8.DecodeLastRuneInString(l[:i])
		after, _ := utf8.DecodeRuneInString(l[j:])
		if (i == 0 || !isLetter(before)) && (j == len(l) || !isLetter(after)) {
			return true
		}
		from = i + 1
	}
	return false
}
