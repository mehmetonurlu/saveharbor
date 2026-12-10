# 0.9.6 fixed — düzeltilen hatalar

1. cmd/saveharbor-net/selfupdate_windows.go (extractNet): 64 MB üstü dosya sessizce kırpılıp bozuk exe/dll kurulabiliyordu; Close hatası yok sayılıyordu. Artık boyut kontrol ediliyor, Close hatası dönüyor, yarım dosya siliniyor.
2. cmd/saveharbor-net/install_windows.go (copyFile): 64 MB üstü sessiz kırpma; hata durumunda .tmp kalıyordu; son Rename başarısız olursa hedef dosya kayboluyordu. Artık hata veriyor, .tmp siliniyor, eski dosya geri konuyor.
3. cmd/setup/main.go (extract): yazma sonrası Close hatası yok sayılıyordu (disk dolu vb. durumda bozuk dosya kurulurdu).
4. cmd/saveharbor/meta.go (setCustomImage): Close hatası yok sayılıyor ve yarım kopya mevcut kapak görselini bozuyordu. Artık geçici dosyaya yazıp atomik Rename yapıyor.
5. internal/winx/ps_windows.go: PowerShell girdi JSON'u yazılamazsa hata görmezden gelinip boş/yanlış sonuçla devam ediliyordu.

Doğrulama: GOOS=windows go build ./... ve go vet temiz; internal/... testlerinin tamamı (race dahil) geçiyor.
