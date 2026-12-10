// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package winx

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

func powershellPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	p := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return "powershell.exe"
}

// PSQuote PowerShell tek tırnaklı metin.
func PSQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// RunPS PowerShell betiğini gizli çalıştırır. Betik içindeki %%OUT%% bir geçici dosya yoluyla
// değiştirilir; betiğin oraya yazdığı (UTF-8) çıktı döndürülür.
func RunPS(script string, timeout time.Duration) (string, error) {
	f, err := os.CreateTemp("", "saveharbor-ps-*.txt")
	if err != nil {
		return "", err
	}
	out := f.Name()
	f.Close()
	defer os.Remove(out)
	script = strings.ReplaceAll(script, "%%OUT%%", PSQuote(out))
	enc := utf16.Encode([]rune(script))
	b := make([]byte, len(enc)*2)
	for i, v := range enc {
		b[i*2] = byte(v)
		b[i*2+1] = byte(v >> 8)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := HiddenCmd(powershellPath(), "-NoProfile", "-NonInteractive", "-STA", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		err = ctx.Err()
	}
	data, _ := os.ReadFile(out)
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	return strings.TrimSpace(string(data)), err
}

const formsHead = `Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.Application]::EnableVisualStyles()
$owner = New-Object System.Windows.Forms.Form -Property @{TopMost=$true; ShowInTaskbar=$false; StartPosition='CenterScreen'; Width=1; Height=1; Opacity=0}
$owner.Show(); $owner.Activate()
`

// pickFolderPS yedek klasör seçici (COM çalışmazsa).
func pickFolderPS(title, start string) string {
	s := formsHead + `$d = New-Object System.Windows.Forms.FolderBrowserDialog
$d.Description = ` + PSQuote(title) + `
$d.ShowNewFolderButton = $true
if (` + PSQuote(start) + ` -ne '' -and (Test-Path -LiteralPath ` + PSQuote(start) + `)) { $d.SelectedPath = ` + PSQuote(start) + ` }
if ($d.ShowDialog($owner) -eq 'OK') { [IO.File]::WriteAllText(%%OUT%%, $d.SelectedPath, [Text.Encoding]::UTF8) }
$owner.Close()`
	out, _ := RunPS(s, 30*time.Minute)
	return out
}

// pickFilesPS yedek dosya seçici.
func pickFilesPS(title, filter string, multi bool) []string {
	m := "$false"
	if multi {
		m = "$true"
	}
	s := formsHead + `$d = New-Object System.Windows.Forms.OpenFileDialog
$d.Title = ` + PSQuote(title) + `
$d.Filter = ` + PSQuote(filter) + `
$d.Multiselect = ` + m + `
if ($d.ShowDialog($owner) -eq 'OK') { [IO.File]::WriteAllText(%%OUT%%, ($d.FileNames -join "` + "`n" + `"), [Text.Encoding]::UTF8) }
$owner.Close()`
	out, _ := RunPS(s, 30*time.Minute)
	if out == "" {
		return nil
	}
	var res []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			res = append(res, l)
		}
	}
	return res
}

// CreateShortcut .lnk kısayolu oluşturur.
func CreateShortcut(lnk, target, args, workdir, icon, desc string) error {
	return CreateShortcutIcon(lnk, target, args, workdir, icon, 0, desc)
}

// CreateShortcutIcon kısayolu icon dosyasındaki index'inci ikonla oluşturur (0.9.6: Liman teması 1).
func CreateShortcutIcon(lnk, target, args, workdir, icon string, index int, desc string) error {
	_ = os.MkdirAll(filepath.Dir(lnk), 0o755)
	s := `$s = (New-Object -ComObject WScript.Shell).CreateShortcut(` + PSQuote(lnk) + `)
$s.TargetPath = ` + PSQuote(target) + `
$s.Arguments = ` + PSQuote(args) + `
$s.WorkingDirectory = ` + PSQuote(workdir) + `
$s.IconLocation = ` + PSQuote(icon+","+strconv.Itoa(index)) + `
$s.Description = ` + PSQuote(desc) + `
$s.Save()
[IO.File]::WriteAllText(%%OUT%%, 'ok')`
	_, err := RunPS(s, time.Minute)
	return err
}

// Recycle dosya veya klasörü Geri Dönüşüm Kutusu'na gönderir.
func Recycle(path string, isDir bool) error {
	fn := "DeleteFile"
	if isDir {
		fn = "DeleteDirectory"
	}
	s := `Add-Type -AssemblyName Microsoft.VisualBasic
[Microsoft.VisualBasic.FileIO.FileSystem]::` + fn + `(` + PSQuote(path) + `, 'OnlyErrorDialogs', 'SendToRecycleBin')
[IO.File]::WriteAllText(%%OUT%%, 'ok')`
	_, err := RunPS(s, 2*time.Minute)
	return err
}

// ExeInfo exe'den çevrimdışı okunan bilgiler.
type ExeInfo struct {
	ID      string `json:"id"`
	Product string `json:"product"`
	Company string `json:"company"`
	Desc    string `json:"desc"`
	Icon    bool   `json:"icon"`
}

// ExeInfoReq toplu istek.
type ExeInfoReq struct {
	ID  string `json:"id"`
	Exe string `json:"exe"`
	Ico string `json:"ico"`
	Png string `json:"png"`
}

// BatchExeInfo exe sürüm bilgilerini okur ve ikonları PNG'ye çıkarır (tek PowerShell çağrısı).
func BatchExeInfo(reqs []ExeInfoReq) []ExeInfo {
	if len(reqs) == 0 {
		return nil
	}
	inJSON, _ := json.Marshal(reqs)
	f, err := os.CreateTemp("", "saveharbor-in-*.json")
	if err != nil {
		return nil
	}
	in := f.Name()
	defer os.Remove(in)
	_, werr := f.Write(inJSON)
	if cerr := f.Close(); werr != nil || cerr != nil {
		return nil
	}
	s := `$ErrorActionPreference = 'SilentlyContinue'
Add-Type -AssemblyName System.Drawing
$items = Get-Content -LiteralPath ` + PSQuote(in) + ` -Raw -Encoding UTF8 | ConvertFrom-Json
$out = @()
foreach ($it in $items) {
  $r = [ordered]@{ id = $it.id; product = ''; company = ''; desc = ''; icon = $false }
  try { $v = (Get-Item -LiteralPath $it.exe).VersionInfo; $r.product = [string]$v.ProductName; $r.company = [string]$v.CompanyName; $r.desc = [string]$v.FileDescription } catch {}
  try {
    $bmp = $null
    if ($it.ico -and (Test-Path -LiteralPath $it.ico)) { $ic = New-Object System.Drawing.Icon($it.ico, 256, 256); $bmp = $ic.ToBitmap() }
    if (-not $bmp) { $ic = [System.Drawing.Icon]::ExtractAssociatedIcon($it.exe); if ($ic) { $bmp = $ic.ToBitmap() } }
    if ($bmp) { $bmp.Save($it.png, [System.Drawing.Imaging.ImageFormat]::Png); $r.icon = $true }
  } catch {}
  $out += [pscustomobject]$r
}
[IO.File]::WriteAllText(%%OUT%%, (ConvertTo-Json -InputObject @($out) -Depth 3), [Text.Encoding]::UTF8)`
	out, _ := RunPS(s, 5*time.Minute)
	var res []ExeInfo
	_ = json.Unmarshal([]byte(out), &res)
	return res
}

// XboxGame Microsoft Store / Game Pass oyunu.
type XboxGame struct {
	Name string `json:"name"`
	PFN  string `json:"pfn"`
	App  string `json:"app"`
	Dir  string `json:"dir"`
}

// XboxGames MicrosoftGame.config dosyası olan (oyun olarak işaretli) mağaza paketlerini listeler.
func XboxGames() []XboxGame {
	s := `$ErrorActionPreference = 'SilentlyContinue'
$out = @()
$start = @{}
try { Get-StartApps | ForEach-Object { if ($_.AppID) { $start[[string]$_.AppID] = [string]$_.Name } } } catch {}
Get-AppxPackage -PackageTypeFilter Main | Where-Object { -not $_.IsFramework -and $_.InstallLocation -and (Test-Path -LiteralPath (Join-Path $_.InstallLocation 'MicrosoftGame.config')) } | ForEach-Object {
  $p = $_
  $app = ''; $title = ''
  try { $m = Get-AppxPackageManifest $p; $app = [string](@($m.Package.Applications.Application)[0].Id); $title = [string]$m.Package.Properties.DisplayName } catch {}
  try {
    $cfg = [xml](Get-Content -LiteralPath (Join-Path $p.InstallLocation 'MicrosoftGame.config') -Raw)
    $t = [string]$cfg.Game.ShellVisuals.DefaultDisplayName
    if ($t -and -not $t.StartsWith('ms-resource')) { $title = $t }
  } catch {}
  if (-not $title -or $title.StartsWith('ms-resource')) {
    $sa = $start[$p.PackageFamilyName + '!' + $app]
    if ($sa -and -not $sa.StartsWith('ms-resource')) { $title = $sa } else { $title = $p.Name }
  }
  $out += [pscustomobject]@{ name = $title; pfn = $p.PackageFamilyName; app = $app; dir = $p.InstallLocation }
}
[IO.File]::WriteAllText(%%OUT%%, (ConvertTo-Json -InputObject @($out) -Depth 3), [Text.Encoding]::UTF8)`
	out, _ := RunPS(s, 2*time.Minute)
	var res []XboxGame
	_ = json.Unmarshal([]byte(out), &res)
	return res
}
