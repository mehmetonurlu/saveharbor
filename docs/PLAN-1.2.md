# SaveHarbor 1.2 planı: Minecraft instance desteği

Durum: uygulandı (2026-12-11, `mc-instances-1.2` dalı); bağımsız inceleme ve yayın bekliyor. Kod haritası: docs/KOD-HARITASI.md.

## Amaç

Prism, MultiMC, CurseForge gibi launcher'lardaki her modlu instance'ın dünyaları, bugünkü `.minecraft` gibi
dünya dünya yedeklensin: sürüme göre ayrılsın, Drive'a gitsin, sabitlenebilsin, geri yüklenebilsin.
Oynama süresi doğru instance'a yazılsın.

## Bugünkü sorun

- Tarama sadece `%APPDATA%\.minecraft` klasörüne bakıyor.
- Oyun açılınca `--gameDir` okunuyor, ama klasör kütüphanede yoksa süre varsayılan "Minecraft" kartına yazılıyor.
- "Bir Minecraft zaten varsa başkasını ekleme" kuralı iki yerde: taramada ve `addMinecraft`'ta.
- Drive klasörü oyunun adıyla eşleşiyor (`name:minecraft`). Bütün instance'lar "Minecraft" adını taşırsa hepsi
  aynı Drive klasörüne düşer, aynı adlı dünyaların ("New World") yedekleri karışır. Bu yüzden her instance'ın
  kendi adı ve kendi Drive anahtarı olmalı.

## Kararlar (Mehmet, 2026-12)

1. **Kart düzeni:** her instance ayrı kart. Süre, sergileme ve 20'lik yedek sınırı instance başına ayrı.
2. **Hangi instance'lar eklenir:** yalnızca en az bir kez oynanmış olanlar.
3. **Launcher listesi:** aşağıdaki tablodakilerin hepsi.

## Yapılacaklar

### 1. Instance'ları bulma — yeni `mcinstances.go`

| Launcher | Nerede arar | Instance adı |
|---|---|---|
| Prism | `%APPDATA%\PrismLauncher\instances` (ayardaki farklı klasör de okunur) | `instance.cfg` → `name` |
| MultiMC | Kurulum yeri sabit değil; oyun bir kez açılınca `--gameDir`'den öğrenilir ve hatırlanır | `instance.cfg` |
| CurseForge | `%USERPROFILE%\curseforge\minecraft\Instances` | `minecraftinstance.json` |
| Modrinth App | `%APPDATA%\ModrinthApp\profiles` (eski adı `com.modrinth.theseus`) | klasör adı |
| ATLauncher, GDLauncher | bilinen klasörleri | config ya da klasör adı |

Listede olmayan launcher'lar da kapsanır: oyun açıldığında `--gameDir`'den yakalanır.

### 2. Kütüphanede gösterme

- Her instance ayrı Minecraft kartı: ad "Minecraft · All the Mods 9" biçiminde, launcher'ı gösteren küçük rozet
  (Prism, CurseForge…).
- Varsayılan `.minecraft` kartı olduğu gibi kalır.
- "Kütüphanemi ben oluşturacağım" seçeneğini seçen kullanıcılarda instance'lar otomatik eklenmez,
  "Oyun ekle" listesinde bekler.

### 3. Oynanıyor tespiti

- Açılan oyunun `--gameDir` değeri bir instance kartıyla eşleşirse süre o karta yazılır.
- Eşleşmezse instance kütüphaneye eklenir, süre ona yazılır (karar 2: oynanan instance eklenir).
- Varsayılan karta yalnızca `--gameDir` hiç okunamadığında düşer (pencere başlığından tanınan nadir durum).

### 4. Yedekleme ve Drive

- Dünya bazlı yedekleme olduğu gibi kullanılır: `<base>/saves` kuralı, sürüm/dünya klasörleri, 20'lik sınır,
  sabitleme, çakışma kontrolü. Bunlar değişmez.
- Değişen tek şey Drive anahtarı: her instance kendi anahtarını alır, ör. `mc:prism:<instance klasörü>`.
- Drive yapısı: `SaveHarbor-Don't Delete/Minecraft · All the Mods 9/v1.20.1/Dünyam/…`
- Aynı instance başka bilgisayarda da varsa aynı anahtarla aynı klasörü bulur.

### 5. Oyna düğmesi

- Prism ve MultiMC: doğrudan o instance açılır (`--launch` / `-l`).
- Diğerleri: launcher'ın kendisi açılır.

### 6. 1.1.1'den geçiş

- 1.1.1'in instance'lardan topladığı süre "Minecraft" kartında kalır; hangi kısmın hangi instance'a ait olduğu
  kaydedilmediği için geriye dönük ayrılamaz.
- 1.1.1'de `.minecraft` olmadığı için bir instance "Minecraft" adıyla eklenmişse, kartın adı instance'ın adına
  düzelir. Drive'daki yedekleri ve klasörü yerinde kalır (eski anahtar korunur).

### 7. Test ve sürüm

- Sahte klasör ağaçlarıyla tarayıcı testleri.
- Gerçek Prism ve CurseForge komut satırı örnekleriyle `--gameDir` eşleme testleri.
- Önizlemeye (ui_preview) sahte instance kartları.
- Sürüm numarası bütün yerlerde 1.2.0 (yerler kod haritasında), sürüm notları İngilizce ve Türkçe
  (`docs/release-notes/v1.2.0.md`, `docs/CHANGELOG.md`).
- Yayın: `.github/workflows/release.yml` → taslak Release. Güncelleme imzası (.zip.sig) Mehmet'in bilgisayarında atılır.
- Firebase kurallarında değişiklik gerekmiyor.

## Çalışma düzeni

- Çekirdek (madde 1, 3, 4, 6): tek elden, birlikte tasarlanıp yazılır.
- Mekanik işler (sürüm numarası, önizleme kartları, not taslakları) ayrı ve daha ucuz modelle yapılabilir.
- Bitince kodu görmemiş biri bağımsız inceleme yapar.
