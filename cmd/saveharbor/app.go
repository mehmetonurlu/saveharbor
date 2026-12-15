// SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
// https://github.com/mehmetonurlu/saveharbor
// SPDX-License-Identifier: GPL-3.0-only
// Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
// and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	webview2 "github.com/jchv/go-webview2"

	"saveharbor/internal/coop"
	"saveharbor/internal/core"
	"saveharbor/internal/gdrive"
	"saveharbor/internal/i18n"
	"saveharbor/internal/social"
	"saveharbor/internal/winx"
)

const AppVersion = "1.2.0"

// Settings kullanıcı ayarları.
type Settings struct {
	LibraryFolders       []string  `json:"libraryFolders"`
	KeepBackups          int       `json:"keepBackups"`
	AutoBackup           bool      `json:"autoBackup"`
	CheckCloudBeforePlay bool      `json:"checkCloudBeforePlay"`
	OnlineMeta           bool      `json:"onlineMeta"`
	MaxBackupMB          int       `json:"maxBackupMB"`
	GoogleClientID       string    `json:"googleClientId"`
	GoogleClientSecret   string    `json:"googleClientSecret"`
	Ignored              []string  `json:"ignored"`
	DriveRootID          string    `json:"driveRootId"`
	ManifestUpdated      time.Time `json:"manifestUpdated"`
	TrayHintShown        bool      `json:"trayHintShown"`
	CloseToTray          bool      `json:"closeToTray"`
	LiveBackup           bool      `json:"liveBackup"`   // oyun açıkken kaydettiği anda yedekle
	WelcomeShown         bool      `json:"welcomeShown"` // ilk açılıştaki "Google ile giriş" karşılaması

	// Güncellemeler (0.7.0)
	UpdateMode   string   `json:"updateMode"`   // "auto" (varsayılan) ya da "manual"
	UpdateSkip   string   `json:"updateSkip"`   // manuel modda "bu sürümü atla" denen sürüm
	UpdateBad    []string `json:"updateBad"`    // bu bilgisayarda açılamayıp geri dönülen sürümler
	UpdatedFrom  string   `json:"updatedFrom"`  // son güncellemeden önceki sürüm
	NotesVersion string   `json:"notesVersion"` // CurrentNotes'un ait olduğu sürüm
	CurrentNotes string   `json:"currentNotes"` // kurulu sürümün notları ("Neler yeni")
	NotesSeen    bool     `json:"notesSeen"`
	Language     string   `json:"language"` // "en" or "tr" (0.9.0)

	// 0.9.1
	NoShots   bool              `json:"noShots,omitempty"`   // yedeklerin yanına oyun görüntüsü alınmasın
	Removed   map[string]string `json:"removed,omitempty"`   // kütüphaneden kaldırılanlar: klasör -> oyun adı (geri almak için)
	CrashAuto bool              `json:"crashAuto,omitempty"` // çökme raporu sormadan gönderilsin
	CrashSeen string            `json:"crashSeen,omitempty"` // işlenmiş son çökme kaydı (dosya adı)

	// 0.9.3: kütüphane nasıl oluşsun? "auto": bulunan her oyun kendiliğinden eklenir; "manual": bulunan
	// oyunlar "Oyun ekle" listesinde bekler, kullanıcı seçtiklerini ekler. "": hiç seçilmedi (0.9.5'ten
	// önceki kurulumlar): uygulama bir kez sorar, o zamana kadar otomatik gibi davranır.
	// Kurulum sihirbazında (yeni kurulum ve güncelleme), ilk açılışta ya da Ayarlar → Oyun klasörleri'nden seçilir.
	LibraryMode string `json:"libraryMode,omitempty"`

	// 1.2: oyun açıkken öğrenilen Minecraft instance yerleri (MultiMC, taşınabilir Prism, özel klasörler).
	// MCRoots: "launcher|instances klasörü"; MCDirs: tanınmayan launcher'ların oyun klasörleri. Taramada bakılır.
	MCRoots []string `json:"mcRoots,omitempty"`
	MCDirs  []string `json:"mcDirs,omitempty"`

	// 1.3: oyun açıkken görülen emülatör exe'leri ("emülatör|exe yolu"); taşınabilir kurulumların kayıtları
	// exe'nin yanında olduğu için taramada bakılır.
	EmuExes []string `json:"emuExes,omitempty"`

	// 0.9.6: tema. "classic" (boş) ya da "harbor" (Liman). Her temanın renkleri ayrı tutulur.
	Theme      string             `json:"theme,omitempty"`
	Palettes   map[string]Palette `json:"palettes,omitempty"`
	IconTheme  string             `json:"iconTheme,omitempty"`  // kısayol ikonlarının en son uydurulduğu tema
	IconStamps map[string]int64   `json:"iconStamps,omitempty"` // o sırada kısayolların değişme zamanı
}

// manualLibrary kullanıcı kütüphanesini kendisi mi oluşturuyor (0.9.3)?
func (s Settings) manualLibrary() bool { return s.LibraryMode == "manual" }

// UserProfile Google ile ilk girişte kendiliğinden oluşan SaveHarbor profili.
type UserProfile struct {
	Sub       string    `json:"sub"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Given     string    `json:"given"`
	PhotoURL  string    `json:"photoUrl"`
	PhotoRev  int       `json:"photoRev"` // 0: yerel fotoğraf yok
	Created   time.Time `json:"created"`
	LastLogin time.Time `json:"lastLogin"`
	Logins    int       `json:"logins"`
}

// Game kütüphanedeki bir oyun.
type Game struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	NameSource   string          `json:"nameSource"`
	InstallDir   string          `json:"installDir"`
	Exe          string          `json:"exe"`
	Args         string          `json:"args"`
	Source       string          `json:"source"`
	Store        string          `json:"store"`     // steam, epic, ea, ubisoft, gog, battlenet, xbox, "" (bağımsız)
	StoreID      string          `json:"storeId"`   // servisteki kimlik (Steam appid, Epic AppName...)
	StoreRoot    string          `json:"storeRoot"` // servis kök klasörü (Steam: Steam klasörü)
	StoreUser    string          `json:"storeUser"` // Steam hesap kimliği (userdata)
	LaunchURI    string          `json:"launchUri"`
	PlaySource   string          `json:"playSource"` // "steam" ise süre Steam'den gelir
	StoreSeconds int64           `json:"storeSeconds"`
	ExtraSeconds int64           `json:"extraSeconds"` // son aktarımdan beri SaveHarbor'un saydığı
	CloudRestore bool            `json:"cloudRestore"` // Oyna'ya basınca Drive'daki yeni save inilsin mi
	GogID        int64           `json:"gogId,omitempty"`
	SteamAppID   int             `json:"steamAppId,omitempty"`
	Description  string          `json:"description,omitempty"`
	Developers   []string        `json:"developers,omitempty"`
	Publishers   []string        `json:"publishers,omitempty"`
	Genres       []string        `json:"genres,omitempty"`
	Release      string          `json:"release,omitempty"`
	Metacritic   int             `json:"metacritic,omitempty"`
	Images       map[string]bool `json:"images"`
	ImgRev       int             `json:"imgRev"`
	MetaSource   string          `json:"metaSource"`
	MetaTried    time.Time       `json:"metaTried"`
	OfflineDone  bool            `json:"offlineDone"`
	LanUser      string          `json:"lanUser,omitempty"` // Birlikte Oyna: kullanıcının işareti ("yes"/"no")
	LanPCGW      string          `json:"lanPcgw,omitempty"` // PCGamingWiki'nin "LAN play" sonucu ("yes"/"no"/"?")
	LanChecked   time.Time       `json:"lanChecked"`        // PCGamingWiki'ye en son ne zaman bakıldı

	PlaySeconds int64     `json:"playSeconds"`
	LastPlayed  time.Time `json:"lastPlayed"`
	AddedAt     time.Time `json:"addedAt"`
	Favorite    bool      `json:"favorite"`
	Hidden      bool      `json:"hidden"`
	Missing     bool      `json:"missing"`

	SaveRules       []string `json:"saveRules"`
	UserRules       []string `json:"userRules"`
	IgnoredRules    []string `json:"ignoredRules"`
	SaveRulesSource string   `json:"saveRulesSource"`
	ManifestName    string   `json:"manifestName,omitempty"`
	AutoBackup      bool     `json:"autoBackup"`

	LastBackupAt   time.Time `json:"lastBackupAt"`
	LastBackupHash string    `json:"lastBackupHash"`
	LastBackupFile string    `json:"lastBackupFile"`
	PendingUpload  bool      `json:"pendingUpload"`
	LastUploadAt   time.Time `json:"lastUploadAt"`
	DriveFolderID  string    `json:"driveFolderId,omitempty"`
	CloudCount     int       `json:"cloudCount"`
	CloudLatest    time.Time `json:"cloudLatest"`
	CloudChecked   time.Time `json:"cloudChecked"`

	ModFolders []string `json:"modFolders"`
	IgnoreExes []string `json:"ignoreExes,omitempty"` // "Oynamıyorum" denen programlar: bu oyunu açık göstermez (0.7.5)

	// Save güvenliği (0.9.1): bu bilgisayarın Drive ile en son aynı olduğu yedek. Drive'da bundan
	// daha yeni ve başka bir bilgisayardan gelmiş bir yedek varsa üzerine sormadan yükleme yapılmaz.
	CloudBaseHash string         `json:"cloudBaseHash,omitempty"`
	CloudBaseAt   time.Time      `json:"cloudBaseAt"`
	Conflict      *CloudConflict `json:"conflict,omitempty"`

	// 0.9.2: kullanıcı "Geri getir" dedi: otomatik temizlikler (yaratıcı yazılım, genel klasör) bu oyuna dokunmaz.
	Keep bool `json:"keep,omitempty"`

	// 0.9.6: yedek sınırı ve sabitleme (her oyun için ayrı). KeepBackups 0 ise varsayılan: Minecraft'ta
	// her sürümün her dünyası için 20, diğer oyunlarda Ayarlar'daki sayı (10).
	KeepBackups int               `json:"keepBackups,omitempty"`
	PinsOutside bool              `json:"pinsOutside,omitempty"` // sabitlenenler sınırın dışında (istenen kadar sabitlenir)
	Pins        map[string]string `json:"pins,omitempty"`        // sabitli yedeğin dosya adı -> kovası (core.SlotKey; "" = oyunun tamamı)

	// 0.9.6 (Minecraft): yedekler sürüm ve dünya bazında tutulur. Worlds: dünya klasörü (küçük harf) -> durum;
	// UploadQueue: Drive'a yüklenmeyi bekleyen dünya yedekleri (eskiden yeniye); DriveSub: sürüm/dünya klasörlerinin Drive kimlikleri.
	Worlds      map[string]*WorldState `json:"worlds,omitempty"`
	UploadQueue []string               `json:"uploadQueue,omitempty"`
	DriveSub    map[string]string      `json:"driveSub,omitempty"`

	// 1.2 (Minecraft instance'ları): MCLauncher hangi launcher'ın instance'ı (core.MCPrism…; "" = varsayılan
	// .minecraft), MCInstance launcher'daki kimliği (klasör adı). CloudKey doluysa Drive'da oyun yalnızca bu
	// anahtarla aranır: instance'larda "mc:prism:<klasör>", 1.1.1'den gelen kartta eski anahtar ("name:minecraft").
	MCLauncher string `json:"mcLauncher,omitempty"`
	MCInstance string `json:"mcInstance,omitempty"`
	CloudKey   string `json:"cloudKey,omitempty"`

	// 1.3 (emülatörler): Emu hangi emülatörün oyunu (core.Emulators), EmuCode oyunun oradaki kimliği (TitleID,
	// seri no, ROM adı). EmuShared: emülatörün bütün oyunlarının tek kartı (PCSX2 hafıza kartları). Source "emulator".
	Emu       string `json:"emu,omitempty"`
	EmuCode   string `json:"emuCode,omitempty"`
	EmuShared bool   `json:"emuShared,omitempty"`
}

// WorldState bir Minecraft dünyasının yedek durumu (0.9.6).
type WorldState struct {
	Folder       string    `json:"folder"`         // saves altındaki klasör adı (dünyanın kalıcı kimliği)
	Name         string    `json:"name"`           // oyunda görünen ad (level.dat LevelName)
	Version      string    `json:"version"`        // en son oynandığı sürüm ("1.21.4"; bilinmiyorsa "")
	Seed         string    `json:"seed,omitempty"` // tohum etiketi (core.WorldInfo.SeedTag): başka bilgisayardaki aynı adlı dünyadan ayırır
	Hash         string    `json:"hash,omitempty"`
	LastBackupAt time.Time `json:"lastBackupAt"`
	LastFile     string    `json:"lastFile,omitempty"`
	LastUploadAt time.Time `json:"lastUploadAt"`
	// Bu bilgisayarın Drive'daki bu dünyayla en son aynı olduğu yedek (çakışma kontrolü, 0.9.1 ile aynı mantık).
	CloudBaseHash string    `json:"cloudBaseHash,omitempty"`
	CloudBaseAt   time.Time `json:"cloudBaseAt"`
}

// removedKey kaldırılan oyun kaydının anahtarı (Windows yolları büyük/küçük harf duyarsız).
func removedKey(dir string) string { return strings.ToLower(filepath.Clean(dir)) }

// rememberRemoved kaldırılan oyunu "kaldırılanlar" listesine ekler; a.mu tutulurken çağrılır.
// Klasör taramalarda atlanır, oyunun kaydı da geri getirilebilsin diye saklanır.
func (a *App) rememberRemoved(g *Game) bool {
	dir := filepath.Clean(g.InstallDir)
	if dir == "" || dir == "." || genericParent(dir) {
		return false
	}
	dup := false
	for _, d := range a.data.Settings.Ignored {
		if strings.EqualFold(filepath.Clean(d), dir) {
			dup = true
			break
		}
	}
	if !dup {
		a.data.Settings.Ignored = append(a.data.Settings.Ignored, dir)
	}
	if a.data.Settings.Removed == nil {
		a.data.Settings.Removed = map[string]string{}
	}
	a.data.Settings.Removed[dir] = g.Name
	if a.data.RemovedGames == nil {
		a.data.RemovedGames = map[string]*Game{}
	}
	cp := copyGame(g)
	cp.Conflict, cp.Missing, cp.Keep = nil, false, false
	a.data.RemovedGames[removedKey(dir)] = cp
	return true
}

// CloudConflict Drive'da, bu bilgisayarın henüz görmediği, başka bir bilgisayardan gelmiş daha yeni save.
type CloudConflict struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Created  time.Time `json:"created"`
	Machine  string    `json:"machine"`
	Size     int64     `json:"size"`
	Hash     string    `json:"hash"`
	LocalAt  time.Time `json:"localAt"` // bu bilgisayarın yüklenmeyi bekleyen yedeği
	Found    time.Time `json:"found"`
	Notified bool      `json:"notified"`
	// 0.9.6 (Minecraft): çakışma tek bir dünyada (Version sürüm klasörü, World dünya klasörü).
	Version   string `json:"version,omitempty"`
	World     string `json:"world,omitempty"`
	WorldName string `json:"worldName,omitempty"`
}

type dataFile struct {
	Version  int              `json:"version"`
	Settings Settings         `json:"settings"`
	Games    map[string]*Game `json:"games"`
	// 0.9.2: kütüphaneden kaldırılan oyunların kaydı (oynama süresi, save klasörleri, favori…).
	// "Geri getir" denince oyun bu kayıtla döner; anahtar: removedKey(klasör).
	RemovedGames map[string]*Game `json:"removedGames,omitempty"`
	// 0.9.5: "Kütüphanemi ben oluşturacağım" seçilince kenara alınan oyunlar (anahtar: oyun kimliği).
	// "Oyun ekle" listesinde bekler; eklenince oynama süresi, save'leri ve yedekleriyle aynen döner.
	Shelved map[string]*Game `json:"shelved,omitempty"`
	Profile *UserProfile     `json:"profile,omitempty"`
	Social  SocialData       `json:"social"`
}

// Event arayüze giden bildirim.
type Event struct {
	ID     int64     `json:"id"`
	Kind   string    `json:"kind"` // info, success, error, cloud
	Text   string    `json:"text"`
	GameID string    `json:"gameId,omitempty"`
	Route  string    `json:"route,omitempty"` // tıklanınca gidilecek sayfa (#/friends/...)
	At     time.Time `json:"at"`
}

// App uygulamanın tüm durumu.
type App struct {
	mu       sync.Mutex
	iconMu   sync.Mutex // kısayol ikonları sırayla değişsin (0.9.6)
	dir      string
	data     dataFile
	rev      int64
	dirty    bool
	saveMu   sync.Mutex // data.json yazmaları sırayla
	backedUp bool       // bu oturumda data.json.bak alındı mı (saveMu altında)
	events   []Event
	eventSeq int64
	running  map[string]time.Time
	runExe   map[string]string // oyun -> onu "açık" gösteren programın yolu (0.7.5)
	busy     map[string]string
	scanning bool
	found    map[string]candidate // 0.9.3, elle kütüphane: bilgisayarda bulunup kütüphanede olmayan oyunlar (a.mu)
	lastPing time.Time

	manifest   *core.Index
	manifestMu sync.RWMutex

	drive      *gdrive.Client
	tray       *winx.Tray
	metaQ      chan string
	jobLock    sync.Map // gameID -> *sync.Mutex
	uploadLock sync.Map // gameID -> *sync.Mutex (aynı oyunun yüklemesi tek seferde)

	token  string
	port   int
	url    string
	quitCh chan struct{}

	w            webview2.WebView
	hwnd         uintptr
	started      time.Time
	relaunched   bool
	quitting     atomic.Bool
	checking     atomic.Bool
	crashes      []time.Time
	balloonGame  string
	balloonRoute string
	balloonAt    time.Time     // son sıradan (hata olmayan) Windows bildirimi: art arda gelmesin
	deferred     []deferredMsg // oyun sırasında gösterilmeyen önemli bildirimler (oyun bitince tek bildirim)
	laterRoute   string        // oyun sırasında tıklanan kartın sayfası: SaveHarbor açılınca gidilir
	laterAt      time.Time
	gameNoticeAt map[string]time.Time // arkadaş|oyun → son "oyuna girdi" bildirimi
	upErrShown   map[string]bool      // Drive yükleme hatası bildirilmiş oyunlar (tekrar tekrar bildirilmesin)
	limitNote    sync.Map             // 0.9.6: "oyun|kova" -> son bildirilen sınır durumu (aynı uyarı tekrar tekrar çıkmasın)
	quotaAt      time.Time            // 0.9.6: Drive alanına en son ne zaman bakıldı (a.mu)

	soc       *social.Service // arkadaşlar ve sohbet
	coop      *coop.Manager   // Birlikte Oyna (0.8.0)
	net       *netClient      // ağ servisi borusu
	cr        *coopRuntime
	socMu     sync.Mutex
	socCancel context.CancelFunc
	viewChat  string // arayüzde açık olan sohbet
	viewAt    time.Time

	watchMu  sync.Mutex
	watches  map[string]*gameWatch    // oyun açıkken save klasörü izleyicileri
	session  map[string]*sessionFiles // bu oturumun oyun içi yedekleri (bir sonrakiyle yer değiştirir)
	replaced map[string][]string      // yerine yenisi geldiği için Drive'da silinecek yedekler
	prints   map[string]string        // son görülen save parmak izi (ad+boyut+tarih), hızlı karşılaştırma

	shotMu  sync.Mutex
	shots   map[string]gameShot        // oyunun bu oturumdaki son ekran görüntüsü (zaman çizelgesi)
	runPIDs map[string]map[uint32]bool // açık oyunların süreçleri

	crash *crashInfo // önceki açılıştan kalan çökme kaydı (diag.go)

	updMu        sync.Mutex // güncelleme durumu (updater.go)
	upd          updState
	updChecking  atomic.Bool
	updApply     *readyInfo // kapanışta kurulacak sürüm
	updApplyMode string     // yeni sürüm nasıl açılsın: "tray", "behind" ya da "" (önde)
}

type deferredMsg struct{ title, text, gameID, route string }

func dataDir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	d := filepath.Join(base, "SaveHarbor")
	_ = os.MkdirAll(d, 0o755)
	return d
}

func newApp() *App {
	a := &App{
		dir:      dataDir(),
		running:  map[string]time.Time{},
		runExe:   map[string]string{},
		busy:     map[string]string{},
		metaQ:    make(chan string, 4096),
		quitCh:   make(chan struct{}),
		watches:  map[string]*gameWatch{},
		session:  map[string]*sessionFiles{},
		replaced: map[string][]string{},
		prints:   map[string]string{},
		shots:    map[string]gameShot{},
	}
	a.data = dataFile{Version: 1, Games: map[string]*Game{}, Settings: Settings{
		KeepBackups: 10, AutoBackup: true, CheckCloudBeforePlay: true, OnlineMeta: true, MaxBackupMB: 1024, CloseToTray: true,
		LiveBackup: true,
	}}
	a.loadData()
	a.initLanguage()
	a.initLibraryMode()
	if a.data.Games == nil {
		a.data.Games = map[string]*Game{}
	}
	for _, g := range a.data.Games {
		if g.Images == nil {
			g.Images = map[string]bool{}
		}
	}
	if a.data.Settings.KeepBackups < 1 {
		a.data.Settings.KeepBackups = 10
	}
	if a.data.Settings.MaxBackupMB < 10 {
		a.data.Settings.MaxBackupMB = 1024
	}
	for _, d := range []string{"cache", "backups", "ui"} {
		_ = os.MkdirAll(a.path(d), 0o755)
	}
	a.drive = gdrive.New(a.loadToken(), a.saveToken)
	id, secret := a.googleCreds()
	a.drive.SetCredentials(id, secret)
	if ix, err := core.LoadIndex(a.path("manifest-index.json")); err == nil {
		a.manifest = ix
	}
	return a
}

func (a *App) path(p ...string) string { return filepath.Join(append([]string{a.dir}, p...)...) }

// googleCreds programa gömülü (google_client.json) istemci bilgileri; gömülü yoksa
// (kendi derlemesini yapan biri için) ayarlara elle girilenler.
func (a *App) googleCreds() (string, string) {
	if id, secret := embeddedGoogle(); id != "" {
		return id, secret
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Settings.GoogleClientID, a.data.Settings.GoogleClientSecret
}

func (a *App) loadToken() *gdrive.Token {
	b, err := os.ReadFile(a.path("google.bin"))
	if err != nil {
		return nil
	}
	plain, err := winx.Unprotect(b)
	if err != nil {
		return nil
	}
	var t gdrive.Token
	if json.Unmarshal(plain, &t) != nil || t.Refresh == "" {
		return nil
	}
	return &t
}

func (a *App) saveToken(t *gdrive.Token) error {
	if t == nil {
		return os.Remove(a.path("google.bin"))
	}
	b, _ := json.Marshal(t)
	enc, err := winx.Protect(b)
	if err != nil {
		return err
	}
	return os.WriteFile(a.path("google.bin"), enc, 0o600)
}

// save değişiklikleri diske yazar. Aynı anda birçok yerden çağrılabilir: yazmalar sıraya
// girer (iki yazma aynı geçici dosyaya karışıp data.json'u bozmasın). Oturumun ilk yazmasında
// önceki data.json, data.json.bak olarak saklanır.
func (a *App) save() {
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	a.mu.Lock()
	b, err := json.MarshalIndent(&a.data, "", " ")
	a.dirty = false
	a.mu.Unlock()
	if err != nil {
		return
	}
	cur, tmp := a.path("data.json"), a.path("data.json.tmp")
	f, err := os.Create(tmp)
	if err != nil {
		return
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync() // elektrik kesilirse yarım dosya kalmasın
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return
	}
	if !a.backedUp && isFile(cur) {
		if os.Remove(cur+".bak") == nil || !isFile(cur+".bak") {
			if os.Rename(cur, cur+".bak") == nil {
				a.backedUp = true
			}
		}
	}
	_ = os.Rename(tmp, cur)
}

// loadData data.json'u okur. Bozuksa onu kenara ayırır ve bir önceki yedeğe (data.json.bak) döner.
func (a *App) loadData() {
	cur := a.path("data.json")
	b, err := os.ReadFile(cur)
	if err != nil {
		if b2, err2 := os.ReadFile(cur + ".bak"); err2 == nil { // yeni dosya yazılırken kapanmış
			_ = json.Unmarshal(b2, &a.data)
		}
		return
	}
	if json.Unmarshal(b, &a.data) == nil {
		return
	}
	_ = os.Rename(cur, a.path("data.json.bozuk-"+time.Now().Format("2006-01-02_15-04-05")))
	if b2, err2 := os.ReadFile(cur + ".bak"); err2 == nil {
		_ = json.Unmarshal(b2, &a.data)
	}
}

// touch arayüzün yeniden çekmesi için sürüm numarasını artırır (kilit altında çağrılmalı).
func (a *App) touch() { a.rev++; a.dirty = true }

// gamingLocked kullanıcı şu an oyun oynuyor mu: SaveHarbor'un bildiği bir oyun açık ya da önde tam ekran
// bir pencere var. O sırada Windows bildirimi gösterilmez (a.mu altında çağrılmalı).
func (a *App) gamingLocked() bool {
	return len(a.running) > 0 || winx.ForegroundFullscreen() || winx.FullscreenBusy()
}

// notifyLocked tepsi bildirimi (Windows bildirimi) gösterilip gösterilmeyeceğine karar verir; a.mu altında.
// Oyun sırasında: sıradan bildirimler (yedek alındı, Drive'a yüklendi…) hiç gösterilmez — uygulama içi
// listede durur; hatalar biriktirilir, oyun bitince tek bildirim olarak gösterilir.
// Oyun dışında: hata olmayanlar art arda gelmesin diye en fazla 15 sn'de bir.
func (a *App) notifyLocked(kind, title, text, gameID, route string) bool {
	if kind == "info" || a.tray == nil {
		return false
	}
	if a.gamingLocked() {
		if kind == "error" {
			a.deferred = append(a.deferred, deferredMsg{title, text, gameID, route})
			if len(a.deferred) > 20 {
				a.deferred = a.deferred[len(a.deferred)-20:]
			}
		}
		return false
	}
	if kind != "error" && time.Since(a.balloonAt) < 15*time.Second {
		return false
	}
	if kind != "error" {
		a.balloonAt = time.Now()
	}
	a.balloonGame, a.balloonRoute = gameID, route
	return true
}

func (a *App) addEvent(kind, gameID, route, text string) {
	log.Printf("[%s] %s", kind, text) // sorun raporu için günlüğe (0.9.1)
	a.eventSeq++
	a.events = append(a.events, Event{ID: a.eventSeq, Kind: kind, Text: text, GameID: gameID, Route: route, At: time.Now()})
	if len(a.events) > 200 {
		a.events = a.events[len(a.events)-200:]
	}
}

func (a *App) emit(kind, gameID, text string) {
	a.mu.Lock()
	a.addEvent(kind, gameID, "", text)
	title := "SaveHarbor"
	if kind == "error" {
		title = i18n.T("SaveHarbor · Problem")
	}
	show := !a.uiVisible() && a.notifyLocked(kind, title, text, gameID, "")
	a.mu.Unlock()
	if show {
		a.tray.Balloon(title, text)
	}
}

// emitTo başlığı ve tıklanınca gidilecek sayfası olan bildirim.
func (a *App) emitTo(kind, route, title, text string) {
	a.mu.Lock()
	a.addEvent(kind, "", route, text)
	show := !a.uiVisible() && a.notifyLocked(kind, title, text, "", route)
	a.mu.Unlock()
	if show {
		a.tray.Balloon(title, text)
	}
}

// balloonTo sadece Windows bildirimi gösterir; tıklanınca pencere açılıp sayfaya gider.
// Oyun sırasında gösterilmez, oyun bitince gösterilir.
func (a *App) balloonTo(route, title, text string) {
	a.mu.Lock()
	show := a.notifyLocked("error", title, text, "", route) // önemli sayılır: kısma yok, oyunda bekletilir
	a.mu.Unlock()
	if show {
		a.tray.Balloon(title, text)
	}
}

// flushDeferred oyun bitince bekleyen önemli bildirimleri tek bildirim olarak gösterir (trayTipLoop'tan).
func (a *App) flushDeferred() {
	a.mu.Lock()
	if len(a.deferred) == 0 || a.gamingLocked() {
		a.mu.Unlock()
		return
	}
	list := a.deferred
	a.deferred = nil
	if a.uiVisible() { // pencere açık: zaten uygulama içinde görünüyorlar
		a.mu.Unlock()
		return
	}
	last := list[len(list)-1]
	title, text := last.title, last.text
	if len(list) > 1 {
		title = i18n.Tf("SaveHarbor · %d notifications while you were playing", len(list))
	}
	a.balloonGame, a.balloonRoute = last.gameID, last.route
	a.mu.Unlock()
	a.tray.Balloon(title, text)
}

func (a *App) setBusy(id, text string) {
	a.mu.Lock()
	if text == "" {
		delete(a.busy, id)
	} else {
		a.busy[id] = text
	}
	a.mu.Unlock()
}

func copyGame(g *Game) *Game {
	cp := *g
	cp.SaveRules = append([]string(nil), g.SaveRules...)
	cp.UserRules = append([]string(nil), g.UserRules...)
	cp.IgnoredRules = append([]string(nil), g.IgnoredRules...)
	cp.ModFolders = append([]string(nil), g.ModFolders...)
	cp.Developers = append([]string(nil), g.Developers...)
	cp.Publishers = append([]string(nil), g.Publishers...)
	cp.Genres = append([]string(nil), g.Genres...)
	cp.IgnoreExes = append([]string(nil), g.IgnoreExes...)
	if g.Conflict != nil { // kopya kilitsiz okunur (JSON vb.); asıl kayıt setConflict'te değişiyor
		c := *g.Conflict
		cp.Conflict = &c
	}
	cp.Images = map[string]bool{}
	for k, v := range g.Images {
		cp.Images[k] = v
	}
	cp.UploadQueue = append([]string(nil), g.UploadQueue...)
	if g.Pins != nil {
		cp.Pins = make(map[string]string, len(g.Pins))
		for k, v := range g.Pins {
			cp.Pins[k] = v
		}
	}
	if g.DriveSub != nil {
		cp.DriveSub = make(map[string]string, len(g.DriveSub))
		for k, v := range g.DriveSub {
			cp.DriveSub[k] = v
		}
	}
	if g.Worlds != nil {
		cp.Worlds = make(map[string]*WorldState, len(g.Worlds))
		for k, v := range g.Worlds {
			w := *v
			cp.Worlds[k] = &w
		}
	}
	return &cp
}

func (a *App) game(id string) (*Game, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	g, ok := a.data.Games[id]
	if !ok {
		return nil, false
	}
	return copyGame(g), true
}

// update oyun üzerinde kilit altında değişiklik yapar.
func (a *App) update(id string, f func(g *Game)) {
	a.mu.Lock()
	if g, ok := a.data.Games[id]; ok {
		f(g)
		a.touch()
	}
	a.mu.Unlock()
}

func (a *App) settings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.data.Settings
	s.LibraryFolders = append([]string(nil), s.LibraryFolders...)
	return s
}

func (a *App) jobMutex(id string) *sync.Mutex {
	m, _ := a.jobLock.LoadOrStore(id, &sync.Mutex{})
	return m.(*sync.Mutex)
}

func (a *App) sortedGames() []*Game {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*Game, 0, len(a.data.Games))
	for _, g := range a.data.Games {
		out = append(out, copyGame(g))
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// vars oyun için placeholder değerleri.
func (a *App) vars(g *Game) core.Vars {
	home := os.Getenv("USERPROFILE")
	v := core.Vars{
		"home":               home,
		"winAppData":         os.Getenv("APPDATA"),
		"winLocalAppData":    os.Getenv("LOCALAPPDATA"),
		"winLocalAppDataLow": winx.KnownFolder(winx.FOLDERID_LocalAppDataLow),
		"winDocuments":       winx.KnownFolder(winx.FOLDERID_Documents),
		"winPublic":          os.Getenv("PUBLIC"),
		"winProgramData":     os.Getenv("ProgramData"),
		"winDir":             os.Getenv("WINDIR"),
		"osUserName":         os.Getenv("USERNAME"),
	}
	if v["winLocalAppDataLow"] == "" && home != "" {
		v["winLocalAppDataLow"] = filepath.Join(home, "AppData", "LocalLow")
	}
	if v["winDocuments"] == "" && home != "" {
		v["winDocuments"] = filepath.Join(home, "Documents")
	}
	if g != nil && g.InstallDir != "" {
		v["base"] = g.InstallDir
		v["game"] = filepath.Base(g.InstallDir)
		v["root"] = filepath.Dir(g.InstallDir)
		if g.StoreRoot != "" {
			v["root"] = g.StoreRoot
		}
		if g.Store == "steam" {
			v["storeGameId"] = g.StoreID
			v["storeUserId"] = g.StoreUser
		}
	}
	return v
}

// cloudKeys oyunu Drive'da tanımak için kullanılan anahtarlar (en güvenilirden başlayarak).
func cloudKeys(g *Game) []string {
	if g.CloudKey != "" { // 1.2: instance'lar ve 1.1.1'den geçen kart; ad değişse de klasör aynı kalır
		return []string{g.CloudKey}
	}
	var k []string
	if g.GogID != 0 {
		k = append(k, "gog:"+itoa64(g.GogID))
	}
	if g.SteamAppID != 0 {
		k = append(k, "steam:"+itoa64(int64(g.SteamAppID)))
	}
	if g.ManifestName != "" {
		k = append(k, "db:"+core.Norm(g.ManifestName))
	}
	k = append(k, "name:"+core.Norm(g.Name))
	return k
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }

// initLanguage picks the interface language: the setup wizard's choice (language.txt) wins, then the
// saved setting; installs from before 0.9.0 get the Windows display language once.
func (a *App) initLanguage() {
	s := &a.data.Settings
	if b, err := os.ReadFile(a.path("language.txt")); err == nil {
		if l := i18n.Normalize(string(b)); l != "" {
			s.Language = l
			a.dirty = true
		}
		os.Remove(a.path("language.txt"))
	}
	if i18n.Normalize(s.Language) == "" {
		s.Language = i18n.Detect()
		a.dirty = true
	}
	i18n.Set(s.Language)
}

// pageURL is the window's address; it carries the language so the UI starts in it.
func (a *App) pageURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/?t=%s&lang=%s&theme=%s", a.port, a.token, i18n.Lang(), a.settings().themeName())
}

func (a *App) getManifest() *core.Index {
	a.manifestMu.RLock()
	defer a.manifestMu.RUnlock()
	return a.manifest
}
