# Bilgi penceresi ve dağıtım dosyaları

Tasarım: `2026-12-22-bilgi-ve-dagitim-design.md`. Plan: `../plans/2026-12-22-bilgi-ve-dagitim.md`. 0.11.2 olarak yayınlandı.

## Yapılan hali

- `internal/online`: yanıttaki `body` `Latest.Notes` olur. En çok `MaxNotes` (8 KiB); fazlası bir harfin başında kesilir, sonuna "…" eklenir.
- Öğretmen (`teacher/online.go`): `RunChecks` açılışta `checkOnline(true)`, sonra `checkEvery` (6 saat) aralıkla `checkOnline(false)`; `Service.Close` ile biter. Yalnızca açılıştaki kontrol otomatik kurar. İndirme ya da kurulum sürerken kontrol yapılmaz. Her kontrol zamanını yazar; hata "GitHub'a ulaşılamadı" olarak görünür, ayrıntı loga gider; hata durumu ve bilinen yeni sürümü değiştirmez. Notlar, sorulan son sürümünkidir (yeni sürüm ya da kendi sürümü).
- `OnlineView`'e: `checks`, `checkedAt`, `nextCheck` (son kontrol + 6 saat), `checkError`, `updatedAt`, `notes`, `notesVersion`. Zamanlar Unix ms, 0 = yok.
- Son güncelleme (`updatedAt`): sonuç dosyası bu sürümü hatasız kurduysa onun zamanı, yoksa çalışan programın dosyasının zamanı (`ServerConfig.ProgramFile`, kabukta `os.Executable()`).
- Arayüz:
  - **Bilgi**'deki hata yalnızca ona yol açan bölümde görünür (`errorFrom`). "Bu bilgisayar"da tek satır: `computerError` (başarısız kurulumun hatası, yoksa önceki kurulumun "Son güncelleme başarısız: …"), o da yoksa bu bölümün düğmesinden gelen hata. Altında `checkLines` zamanları ve `Notes.svelte`.
  - **Yeni sürüm var** penceresi `room.error`'u göstermez; notları gösterir. **Sonra** yalnızca o sürüm için kapatır.
  - Notlar düz metindir (`{text}`, `pre-wrap`); `{@html}` hiçbir yerde yok.
- Dosya adları: `make build windows` `bin/` altına üçünü birlikte çıkarır: `Sinif-Ogretmen-<v>-windows-amd64.exe`, `Sinif-Ogrenci-…`, `Sinif-Kurulum-…` (WebView2'li). Eski adlar ve `bin/kurulum/` silinir. `make windows` ve `make kurulum` birer parçasıdır. Linux `bin/Sinif-<v>-linux-<mimari>-deneme`, macOS `bin/Sinif-<v>-macos-{arm64,amd64}-deneme`. `make check` = `test` + `build windows`.
- `make yayinla` dört dosya yükler: güncelleme, WebView2'siz kurulum, iki taşınabilir dosya. Güncelleme dosyasının adı ve içindeki `SinifKurulum.exe` değişmedi; eski sürümler varlığı aynı adla bulur, yeni `.exe` varlıklarını `.sinifguncelleme` uzantısı olmadığı için yok sayar.

## Uygulayanın kararları

- Yöntemin adı planlanan `check` değil `checkOnline`: `Service.check(password)` zaten var.
- Kullanıcıya görünen metinlerdeki `Ogretmen.exe`, `Ogrenci.exe`, `SinifKurulum.exe` adları "Sinif-Ogretmen / Sinif-Ogrenci / Sinif-Kurulum dosyası" oldu.
- `frontend/tsconfig.json`: `noEmit` ve `allowImportingTsExtensions`. `info.ts` `./when.ts`'i içe alıyor; Node testleri uzantıyı istiyor. Vite tsc çıktısı kullanmıyor.
- `SETUP` makrosu hedef klasörü silmez (kurulum artık `bin/`'e yazılıyor); `bin/update`'i `update` hedefi siler.
- 0.11.2'den sonra: `make guncelleme` → `make update`, `bin/guncelleme/` → `bin/update/`. Yayın biçimi [Wails updater](https://wails.io/guides/updater/) standardında: `bin/update/` GitHub'a gidenlerin aynısıdır (WebView2'siz kurulum, iki taşınabilir dosya, `Sinif-<v>.sinifguncelleme`, `SHA256SUMS`, `manifest.json`). Manifest, Wails Update Manifest schemaVersion 1; her dosya yayın anahtarıyla ed25519ph (SHA-512 özet, base64) imzalı, adresler `…/releases/download/v<v>/<dosya>`, platform `windows`, mimari `amd64`, ilk dosya kurulum (Wails ilk eşleşeni seçer). `release liste` yazar (`release.MakeManifest`, `release.Checksums`); `make update` sonunda `sha256sum -c` ve `wails3 updater verify` çalıştırır. Önce düşünülen `-update` eki ve `github/` alt klasörü kalktı: manifest'teki adlar GitHub'dakilerle aynı olmalı. `wails3 updater manifest` kullanılmadı, çünkü özel anahtarı PEM olarak ikinci kez diske yazmak gerekirdi. Wails'in `pkg/updater`'ı da kullanılmadı: çalışan exe'yi yerinde değiştirir; Program Files'a standart kullanıcı yazamaz, kurulum görev ve izinleri de kurar, öğrenci internete çıkmaz.
- `TestScanAskApprove` Wine'da 10 denemede 3 kez düşüyordu: öğretmen `PairDone`'u okuyunca cihazı ekler, öğrenci ise eşleşmeyi bağlantı kapandıktan sonra yazar; test arayı beklemiyordu. Test artık öğrencinin bitirmesini bekler (Wine'da 20/20).
- Kontrol başarısız olunca "Failed" durumu korunur; başarılı kontrolde aynı sürüm için de korunur, başka bir yeni sürüm "Available" yapar.

## Testler

- `internal/online`: `TestLatestNotes`, `TestLatestNotesCut`.
- `internal/teacher/online_test.go`: `TestCheckRecordsTimes`, `TestCheckFailureRecorded`, `TestNotesOfNewerAndOwn`, `TestLaterCheckNeverInstalls`, `TestCheckSkippedWhileInstalling`, `TestRunChecksRepeats`, `TestUpdatedAt`, `TestChecksOff`.
- `frontend/src/teacher/info.test.ts`: kapatılan sürüm, tek hata, zaman satırları.
- Gerçek Windows'ta denenmedi: 6 saatlik döngünün uyku sonrası davranışı, `os.Executable()` zamanı, yeni adlı dosyaların SmartScreen'de görünüşü.
