# Uzaktan güncelleme Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Öğretmen, yayın anahtarıyla imzalı bir güncelleme dosyasıyla önce kendini, sonra eski sürümdeki her öğrenciyi yerel ağdan, kendiliğinden günceller; iki programda bilgi sayfası olur.

**Architecture:** Yeni `internal/release` paketi dosya biçimini, Ed25519ph imzasını ve sürüm karşılaştırmasını tek yerde tutar. Öğretmen dosyayı oturum bağlantısı üstünden yeni, dondurulmuş güncelleme mesajlarıyla gönderir. Öğrenci dosyayı kullanıcıların yazabildiği klasöre koyar ve SYSTEM olarak çalışan `SinifGuncelle` görevini başlatır. Görev dosyayı yalnızca yöneticinin yazabildiği klasöre kopyalar, orada denetler ve kurulumu `/S /RESULT=` ile başlatıp çıkar.

**Tech Stack:** Go 1.27.5 (`crypto/ed25519` Ed25519ph, `crypto/sha512`), Wails v3.1.0, Svelte 5, schtasks XML.

**Spec:** `docs/superpowers/specs/2026-12-22-uzaktan-guncelleme-design.md`

## Global Constraints

- Arayüz metinleri Türkçe, kod adları İngilizce. Yeni bağımlılık yok. Kendi kriptografimiz yok: yalnızca `ed25519.Sign`/`VerifyWithOptions` ile `crypto.SHA512` (Ed25519ph).
- Özel yayın anahtarı repoya girmez; varsayılan yeri `$(HOME)/.config/sinif/yayin-anahtari`, `.env`'deki `RELEASE_KEY` ile değişir. Açık anahtar `build/yayin.pub` (onaltılık, tek satır) repoya girer ve `-ldflags -X derslik/internal/release.PublicKey=…` ile gömülür. Açık anahtarsız derleme uzaktan güncellemeyi kapatır, başka hiçbir şeyi değil.
- Dosya tavanı `release.MaxSize = 256 << 20`. Başlık JSON'u en çok 1024 bayt.
- Kurulacak sürüm kurulu olandan **kesinlikle yeni** olmalı (`x.y.z` sayısal). `production` program yalnızca `production` dosyayı kabul eder; `development` program ikisini de.
- Öğretmen öğrencilere yalnızca `config.Version` ile aynı sürümdeki dosyayı gönderir. Eski öğrenci, bağlanınca kendiliğinden güncellenir (kullanıcının kararı).
- Ders, yayın, tahta, kilit veya dosya gönderimi sürerken gönderim başlamaz; öğrenci kilitteyken veya yayın gösterirken teklifi reddeder.
- Güncelleme mesajları dondurulmuştur: alan adları ve türleri sonraki sürümlerde değişmez. `Hello` ve `Welcome`'a yalnızca isteğe bağlı alan eklenir. `protocol.Version` 7 olur.
- Yönetici yetkisiyle pencere açılmaz; `--apply-update` penceresizdir. Taşınabilir sürüm güncelleme almaz ve görev kurmaz.
- Her gönderim ve sonucu `audit.jsonl`'a yazılır.
- Commit yalnızca kullanıcının onayıyla atılır. Görevlerdeki "Commit" adımları önerilen ara noktalardır; kullanıcı tek commit isterse hepsi sonda birleşir.

## Review Focus

1. Gönderim yarıda kopar (bağlantı, öğretmen kapanır): geçici dosya silinir, hiçbir şey kurulmaz, sonraki bağlanmada yeniden denenir. → Task 4, Task 5 testleri.
2. Öğrenci bilgisayarındaki bir kullanıcı `gelen-guncelleme`'ye imzasız, eski, geliştirme kipli, bağlantı (link) ya da çok büyük dosya koyar ve görevi başlatır: dosya silinir, sonuç hatayla yazılır, hiçbir şey çalışmaz. → Task 6 testleri.
3. Kurulum hep başarısız olan bir öğrenci (örneğin disk dolu): öğretmen aynı sürümü her yeniden bağlanmada sonsuza kadar göndermez; yalnızca "Öğrencileri güncelle" yeniden dener. → Task 4 testi.
4. Öğretmen yanlış dosya seçer (bozuk, eski, aynı sürüm, geliştirme, başka biçim): açık Türkçe hata, önceki geçerli dosya korunur. → Task 3 testi.
5. Güncelleme sürerken ders başlatılır: gönderim durmaz ama yalnızca-güncelleme oturumu izlenmez, kilitlenmez, yayın almaz. → Task 4 testi.

---

### Task 1: `internal/release`: sürüm, dosya biçimi, imza, anahtar

**Files:**
- Create: `internal/release/release.go`, `internal/release/key.go`, `internal/release/release_test.go`

**Interfaces:**
- Produces:
  - `var PublicKey string` (onaltılık, ldflags ile)
  - `func Key() (ed25519.PublicKey, bool)` — boş ya da bozuksa `false`
  - `const MaxSize int64 = 256 << 20`, `const Extension = ".sinifguncelleme"`
  - `type Header struct { Version string \`json:"version"\`; Mode string \`json:"mode"\`; Size int64 \`json:"size"\` }`
  - `func Newer(a, b string) bool` — `a`, `b`'den kesinlikle yeniyse; çözülemeyen sürüm hiçbir şeyden yeni değildir
  - `func Write(w io.Writer, h Header, installer io.Reader, key ed25519.PrivateKey) error`
  - `func Verify(r io.ReaderAt, size int64, key ed25519.PublicKey) (Header, *io.SectionReader, error)` — dönen bölüm kurulum dosyasıdır
  - `func Check(h Header, installed, mode string) error` — `ErrNotNewer`, `ErrMode` (Türkçe metinli)
  - `var ErrSignature, ErrFormat, ErrNotNewer, ErrMode error`
  - `func GenerateKey(path string) (pub string, err error)` — dosya varsa hata; `0600`, klasörü `0700` oluşturur
  - `func LoadKey(path string) (ed25519.PrivateKey, error)`

Biçim: `"SINIFGUN"` (8 bayt) | başlık boyu (`uint32`, big-endian) | başlık JSON | kurulum baytları | 64 bayt imza. İmza, imzadan önceki her şeyin SHA-512 özeti üzerinden Ed25519ph'dir (`ed25519.Options{Hash: crypto.SHA512}`). `Verify` özeti `io.NewSectionReader` üzerinden akışla hesaplar; `size` `MaxSize`'ı aşarsa veya `Header.Size` gerçek boyla tutmazsa `ErrFormat`.

- [ ] **Step 1: Testleri yaz** (`release_test.go`):
  - `TestNewer`: `Newer("0.10.0","0.9.4")==true`, `Newer("0.9.4","0.9.4")==false`, `Newer("0.9.3","0.9.4")==false`, `Newer("1.0","0.9.4")==false`, `Newer("x","0.1.0")==false`.
  - `TestRoundTrip`: `Write` sonra `Verify` aynı başlığı ve aynı kurulum baytlarını döner.
  - `TestTampered`: herhangi bir bayt (başlık, gövde, imza) değişince `errors.Is(err, ErrSignature)` ya da `ErrFormat`; başka anahtarla `ErrSignature`; kesik dosya `ErrFormat`; `MaxSize+1` boyunda `ErrFormat` (dosyayı okumadan).
  - `TestCheck`: `Check({Version:"0.10.0",Mode:"production"},"0.9.4","production")==nil`; aynı sürüm `ErrNotNewer`; `Mode:"development"` ile production program `ErrMode`; development program production dosyayı kabul eder.
  - `TestGenerateKey`: ikinci çağrı hata verir ve dosyayı değiştirmez; `LoadKey` ile imzalanan dosya dönen açık anahtarla doğrulanır.
- [ ] **Step 2: Çalıştır, kaldığını gör.** `go test ./internal/release` → derleme hatası.
- [ ] **Step 3: Kodu yaz.**
- [ ] **Step 4: Geçtiğini gör.** `go test -race ./internal/release` → ok.
- [ ] **Step 5: Commit.** `git add internal/release && git commit -m "release: imzalı güncelleme dosyası"`

### Task 2: Yayın aracı ve Makefile

**Files:**
- Create: `cmd/release/main.go`
- Modify: `Makefile`, `.env.example`, `.gitignore` (`/bin/` zaten var; değişiklik gerekmiyorsa dokunma)

**Interfaces:**
- Consumes: Task 1 `GenerateKey`, `LoadKey`, `Write`, `Header`.
- Produces: `go run ./cmd/release anahtar <yol>` (açık anahtarı stdout'a yazar); `go run ./cmd/release paketle -key <yol> -version <v> -mode <m> -in <exe> -out <dosya>`.
- Make: `RELEASE_KEY ?= $(HOME)/.config/sinif/yayin-anahtari`; `KEY_FLAG = -X derslik/internal/release.PublicKey=$(shell cat build/yayin.pub 2>/dev/null)` bütün `go build` satırlarına (Windows, taşınabilir, kurulum, Linux, macOS) eklenir.
  - `make yayin-anahtari`: anahtarı oluşturur, açık anahtarı `build/yayin.pub`'a yazar. Anahtar varsa durur ve "Anahtar zaten var: …" der.
  - `make guncelleme`: `kurulum` gibi derler ama WebView2'yi **eklemez**; `bin/guncelleme/Sinif-$(VERSION)$(EXT)` üretir. Anahtar dosyası yoksa `$(error Yayın anahtarı yok: … make yayin-anahtari ile oluşturun ve yedekleyin)`. `VERSION`, `go list` ya da `grep` ile `internal/config/config.go`'dan okunur.

- [ ] **Step 1:** `cmd/release`'i yaz; argüman hatalarında Türkçe kullanım metni ve çıkış kodu 2.
- [ ] **Step 2:** Makefile hedeflerini ekle; `yardim` listesine iki satır ekle; `.env.example`'a `RELEASE_KEY` açıklaması ekle ("Özel yayın anahtarı. Repoya koymayın, yedekleyin; kaybolursa uzaktan güncelleme biter.").
- [ ] **Step 3: Doğrula.** Geçici anahtarla: `make yayin-anahtari RELEASE_KEY=/tmp/…/k` → `build/yayin.pub` oluşur; ikinci çalıştırma durur. `make guncelleme RELEASE_KEY=/tmp/…/k` → `bin/guncelleme/Sinif-0.9.4.sinifguncelleme`; boyu 30 MB'tan küçük. Bu doğrulamadan sonra deneme `build/yayin.pub` silinir; gerçek anahtarı kullanıcı kendisi oluşturur.
- [ ] **Step 4: Commit.** `git add cmd/release Makefile .env.example && git commit -m "Yayın anahtarı ve güncelleme dosyası derlemesi"`

### Task 3: Protokol ve öğretmenin güncelleme dosyası

**Files:**
- Create: `internal/protocol/update.go`, `internal/protocol/update_test.go`, `internal/teacher/update.go`, `internal/teacher/update_test.go`
- Modify: `internal/protocol/messages.go` (`Version = 7`, decoder listeleri, `Hello`/`Welcome` alanları), `internal/teacher/server.go` (`ServerConfig`), `internal/teacher/service.go`

**Interfaces:**
- Produces (protokol, hepsi dondurulmuş):
  - `UpdateOffer{UpdateID uint32 "updateId"; Version string "version"; Size int64 "size"}` — öğretmenden
  - `UpdateEnd{UpdateID}`, `UpdateCancel{UpdateID}` — öğretmenden
  - `UpdateRequest{}` — öğrenciden
  - `UpdateResult{UpdateID uint32; OK bool "ok"; Reason string "reason"}` — öğrenciden; `Reason` en çok 200 karakter
  - `UpdateChunk` ikili mesaj: `Chunk` ile aynı düzen, tür baytı `4`; `EncodeUpdateChunk(c UpdateChunk) ([]byte, error)`; yalnızca `FromTeacher` yönünde çözülür
  - `Hello.LastUpdate *UpdateOutcome "lastUpdate,omitempty"`, `UpdateOutcome{Version string; Error string; At time.Time}`
  - `Welcome.AppVersion string "appVersion,omitempty"`
- Produces (öğretmen):
  - `ServerConfig.UpdateDir string`, `ServerConfig.ReleaseKey ed25519.PublicKey`, `ServerConfig.BuildMode string`, `ServerConfig.PickUpdate func() (string, error)`, `ServerConfig.RunInstaller func(exe string) error`
  - `type UpdateView struct { Own string; Portable bool; Package string; CanInstall bool; Newest string; Students map[string]int; Busy string; Problem string }` (JSON adları küçük harfle)
  - `func (s *Server) ChooseUpdate() (UpdateView, error)`, `func (s *Server) UpdateView() UpdateView`, `func (s *Server) InstallUpdate() error`
  - `Service` aynı adları sarar; `ChooseUpdate` kilitliyken `errLocked`.

`ChooseUpdate`: `PickUpdate` ile yol alır, `release.Verify` + `release.Check(h, …)` ile denetler (aynı sürüm burada `ErrNotNewer` değil kabul edilir, çünkü dağıtım dosyası budur: `h.Version == config.Version` ya da `Newer(h.Version, own)`). Geçerse `UpdateDir/<sürüm>.sinifguncelleme`'ye kopyalar, diğerlerini siler. Açılışta `UpdateDir` taranır, geçerli ve `>= own` olan tek dosya tutulur. `InstallUpdate`: dosya `own`'dan yeni değilse hata; kurulum bölümünü `os.MkdirTemp` altına `SinifKurulum.exe` olarak yazar ve `RunInstaller` çağırır; taşınabilirde "Taşınabilir sürüm kendini güncellemez. Yeni Ogretmen.exe dosyasını kullanın."

- [ ] **Step 1: Testleri yaz.**
  - `protocol/update_test.go`: her mesajın kodlanıp ters yönde **reddedildiği**, `UpdateOffer` için `Size` `0` ve `MaxSize+1` ile, `Version` 33 karakterle reddi; `UpdateChunk` yalnızca öğretmenden; `Hello` `LastUpdate` olmadan 6'daki gibi çözülür.
  - `teacher/update_test.go` `TestChooseUpdate`: bozuk dosya, başka anahtar, eski sürüm, geliştirme dosyası (production'da) → Türkçe hata ve önceki dosya yerinde; geçerli `own` sürümü → `Package == own`, `CanInstall == false`; daha yeni sürüm → `CanInstall == true`. Yeniden açılan sunucu dosyayı `UpdateDir`'den bulur.
- [ ] **Step 2:** `go test ./internal/protocol ./internal/teacher` → kalır.
- [ ] **Step 3:** Kodu yaz.
- [ ] **Step 4:** `go test -race ./internal/protocol ./internal/teacher` → ok. Sürümü 6 bekleyen testleri 7'ye çek.
- [ ] **Step 5: Commit.** `git commit -m "Güncelleme mesajları ve öğretmenin güncelleme dosyası"`

### Task 4: Öğretmenin dağıtımı

**Files:**
- Modify: `internal/teacher/update.go`, `internal/teacher/server.go` (`serve`, `session`, `DeviceView`), `internal/teacher/audit.go`
- Test: `internal/e2e/update_test.go` (Task 5 ile birlikte geçer; bu task'ta öğretmen tarafı birim testleri)

**Interfaces:**
- Consumes: Task 3.
- Produces:
  - `session.updateOnly bool`: protokolü farklı ama dağıtılacak dosya olan öğrenci. `askWatch`, yayın, tahta, kilit ve dosya gönderimi bu oturumları atlar; `Devices()` onları `StatusUpdate` ile gösterir.
  - `DeviceView.Version string`, `DeviceView.Update DeviceUpdate` → `DeviceUpdate{State string "state"; Percent int "percent"; Reason string "reason"}`; `State`: `""`, `"sending"`, `"installing"`, `"failed"`.
  - `func (s *Server) UpdateStudents() (int, error)` — bağlı, eski ve gönderilmeyenlere yeniden dener; meşgulse `errUpdateBusy` ("Ders, yayın, kilit veya dosya gönderimi sürerken öğrenciler güncellenemez.").
  - Audit: `EventUpdateSent = "update_sent"`, `EventUpdateFailed = "update_failed"`.

Akış: `serve` `Hello`'yu okuduktan sonra `Welcome{Protocol: Version, AppVersion: config.Version}` gönderir. Protokol farklıysa: dağıtılacak dosya `release.Newer(pkg, hello.AppVersion)` ve meşgul değilse `updateOnly` oturum açılır, yoksa bugünkü gibi `CloseUpdateRequired`. Protokol aynıysa ve `Newer(pkg, hello.AppVersion)` ise normal oturum açılır ve gönderim kendiliğinden başlar. Gönderim, dosya gönderimindeki `sendFile` yapısıyla aynıdır: oturum context'i, `protocol.ChunkSize` parçalar, parçalar arasında durdurma denetimi. `UpdateEnd` sonrası `UpdateResult` için en çok 60 saniye beklenir.

Kendiliğinden yeniden deneme kuralı: bir cihaz için aynı sürüm, öğrenci başarısızlık bildirdiyse (`UpdateResult.OK == false` ya da `Hello.LastUpdate.Error != ""` ve `LastUpdate.Version == pkg`) yeniden kendiliğinden **gönderilmez**; yalnızca `UpdateStudents` ya da öğrencinin `UpdateRequest`'i gönderir. Bu bilgi bellekte tutulur (`map[identity.Fingerprint]string` başarısız sürüm).

- [ ] **Step 1: Testleri yaz** (`teacher/update_test.go`, sahte `transport` çifti ya da mevcut test yardımcılarıyla):
  - `TestUpdateOnlySessionIsNotWatched`: `updateOnly` oturum açıkken `StartLesson` → o oturuma `WatchStart` gitmez.
  - `TestNoAutoRetryAfterFailure`: öğrenci `UpdateResult{OK:false}` döndükten sonra yeniden bağlanınca teklif gelmez; `UpdateStudents()` sonrası gelir.
  - `TestUpdateBusy`: ders sürerken `UpdateStudents` → `errUpdateBusy`; yeni bağlanan eski öğrenciye teklif gitmez.
- [ ] **Step 2:** Çalıştır, kaldığını gör.
- [ ] **Step 3:** Kodu yaz.
- [ ] **Step 4:** `go test -race ./internal/teacher` → ok.
- [ ] **Step 5: Commit.** `git commit -m "Öğretmen eski öğrencilere güncellemeyi kendiliğinden gönderir"`

### Task 5: Öğrencinin alması

**Files:**
- Create: `internal/student/update.go`, `internal/e2e/update_test.go`
- Modify: `internal/student/agent.go` (`session`, `Agent` alanları, `Status`), `internal/student/store.go`

**Interfaces:**
- Consumes: Task 3 mesajları, Task 1 `Verify`/`Check`/`Newer`.
- Produces:
  - `type UpdateInbox struct { Dir string; ResultFile string; Key ed25519.PublicKey; Portable bool; Apply func() error }` — `Apply` güncelleme görevini başlatır; Linux'ta testler sahte verir.
  - `Agent.Update UpdateInbox`, `Agent.OnUpdate func(UpdateState)`, `func (a *Agent) RequestUpdate()`
  - `type UpdateState struct { Version string; TeacherVersion string; State string; Percent int; Error string }`; `State`: `"current"`, `"teacher-newer"`, `"receiving"`, `"installing"`, `"failed"`, `"portable"`.
  - `StatusUpdating Status = "updating"`
  - `const StagedName = "gelen.sinifguncelleme"`

Kurallar: teklif yalnızca `!Portable`, `Key` dolu, `release.Newer(offer.Version, config.Version)`, `Size <= MaxSize`, kilitli değil ve yayın göstermiyorken kabul edilir; yoksa `UpdateResult{OK:false, Reason}`. Yazma `files.go`'daki gibi `os.Root` ve `O_EXCL` ile `.gelen-<id>` geçici dosyasına yapılır; kopma, `UpdateCancel` ve oturum sonu geçici dosyayı siler. `UpdateEnd`'de dosya `release.Verify` + `Check` ile denetlenir, `StagedName` olarak taşınır, `UpdateResult{OK:true}` gönderilir, sonra `Apply()` çağrılır. `Hello.LastUpdate`, `ResultFile` varsa ondan okunur. `Welcome.Protocol != Version` ise oturum yalnızca-güncelleme döngüsüne girer: güncelleme mesajları dışındaki her mesaj oturumu `errUpdate` ile bitirir; dosya yoksa ya da kapatılırsa bugünkü `StatusUpdate` davranışı sürer.

- [ ] **Step 1: e2e testlerini yaz** (`internal/e2e/update_test.go`; `lab`'a `release.GenerateKey` ile anahtar, öğretmene `UpdateDir`, öğrenciye `UpdateInbox` ekle; eski öğrenci için `config.Version`'u değiştirmek yerine öğrenci tarafında sürümü dışarıdan veren bir alan kullan: `Agent.AppVersion string`, boşsa `config.Version`):
  - `TestOldStudentIsUpdated`: öğretmen dosyası `own`; `AppVersion:"0.0.1"` öğrenci bağlanır → `Apply` bir kez çağrılır, `StagedName` dosyası `Verify`'dan geçer, öğretmende `DeviceUpdate.State` `"installing"`, audit'te `update_sent`.
  - `TestOldProtocolStudentIsUpdated`: öğrencinin `Hello.Protocol`'u 6 → yalnızca-güncelleme kipiyle aynı sonuç; ders sürse de o öğrenci izlenmez.
  - `TestUpdateCutShort`: gönderim ortasında bağlantı kesilir → `Dir`'de geçici dosya kalmaz, `Apply` çağrılmaz; yeniden bağlanınca tamamlanır.
  - `TestUpdateRefused`: öğrenci kilitliyken → `OK:false`; taşınabilir öğrenci → `OK:false`, `Apply` yok; öğretmenin dosyası öğrencinin sürümünden yeni değilse teklif hiç gelmez.
  - `TestRequestUpdate`: başarısızlıktan sonra `RequestUpdate()` → yeniden gönderilir.
- [ ] **Step 2:** `go test ./internal/e2e -run Update` → kalır.
- [ ] **Step 3:** Kodu yaz.
- [ ] **Step 4:** `go test -race ./internal/...` → ok.
- [ ] **Step 5: Commit.** `git commit -m "Öğrenci güncellemeyi alır ve görevi başlatır"`

### Task 6: Güncelleme görevi ve kurulum

**Files:**
- Create: `internal/setup/apply.go` (platformdan bağımsız kopyala-denetle mantığı), `internal/setup/apply_test.go`, `internal/setup/apply_windows.go`
- Modify: `internal/setup/plan.go` (`ParseArgs`: `/RESULT=`; `updateTaskXML`), `internal/setup/setup_windows.go` (görev, klasörler, sonuç yazma, kaldırma), `internal/config/config.go` (`Options.ApplyUpdate`, `--apply-update`), `internal/shell/shell.go` (dağıtım)

**Interfaces:**
- Consumes: Task 1.
- Produces:
  - `func Stage(staged, work string, key ed25519.PublicKey, installed, mode string) (installer string, err error)` (`apply.go`): `staged`'i `os.Lstat` ile denetler (yalnızca düz dosya, `<= MaxSize`), `work`'e kopyalar, kopyayı `Verify` + `Check` ile denetler, kurulum bölümünü `work/SinifKurulum.exe` olarak yazar; her durumda `staged`'i siler, hatada `work` içeriğini siler.
  - `func ApplyUpdate(key ed25519.PublicKey, log *slog.Logger) error` (`apply_windows.go`): yollar `ProgramData\Sinif\student\gelen-guncelleme\gelen.sinifguncelleme`, `ProgramData\Sinif\guncelleme` (`acl.Dir`); `Stage` sonra kurulumu `/S /RESULT=<ProgramData\Sinif\student\son-guncelleme.json>` ile **ayrık** başlatır ve döner. `Stage` hatasında sonucu kendisi yazar.
  - `Args.Result string`; `Install` bittiğinde (hata ya da başarı) `Result` doluysa `{"version","error","at"}` yazar.
  - `updateTaskName = "SinifGuncelle"`; görev SYSTEM (`S-1-5-18`), `HighestAvailable`, tetikler: açılış ve 15 dakikada bir; `taskSDDL` ile kullanıcılar başlatabilir; eylem `sinif.exe --apply-update`. Yalnızca öğrenci rolünde ve taşınabilir değilken kaydedilir; kaldırmada silinir.
  - `student\gelen-guncelleme` `acl.SharedDir` ile; kaldırmada silinir.

- [ ] **Step 1: Testleri yaz** (`apply_test.go`, Linux'ta çalışır):
  - `TestStageGood`: geçerli dosya → `installer` içeriği özgün kurulum baytlarıyla aynı, `staged` silinmiş.
  - `TestStageRefuses`: imzasız, başka anahtar, eski sürüm, geliştirme dosyası (production), `MaxSize+1` boyu (seyrek dosya), sembolik bağlantı, klasör → hata; `staged` ve `work` içeriği silinmiş; hiçbir `SinifKurulum.exe` yok.
  - `plan_test.go`: `ParseArgs([]string{"/S", "/RESULT=C:\\x.json"})` → `Result`; `updateTaskXML` SYSTEM ve `--apply-update` içerir.
- [ ] **Step 2:** `go test ./internal/setup` → kalır.
- [ ] **Step 3:** Kodu yaz. Öğrenci kabuğunda `UpdateInbox.Apply`: `schtasks.exe /Run /TN SinifGuncelle` (penceresiz).
- [ ] **Step 4:** `go test -race ./internal/setup ./internal/config` ve `make test windows` → ok.
- [ ] **Step 5: Commit.** `git commit -m "Güncelleme görevi: kopyala, denetle, kur"`

### Task 7: Bilgi sayfaları

**Files:**
- Create: `frontend/src/teacher/Info.svelte`, `frontend/src/student/Info.svelte`, `internal/shell/info.go`
- Modify: `frontend/src/teacher/TeacherApp.svelte` (üst çubukta **Bilgi**, uyarı şeridi), `frontend/src/teacher/DeviceTile.svelte` ve `DeviceEdit.svelte` (sürüm, güncelleme yüzdesi, hata), `frontend/src/main.ts` (`view=info`), `internal/shell/student.go` (menüye **Bilgi**), `internal/shell/teacher.go` (`PickUpdate`, `RunInstaller` = UAC ile `runElevated`)

**Interfaces:**
- Consumes: Task 3 `Service.UpdateView/ChooseUpdate/InstallUpdate`, Task 4 `UpdateStudents`, `DeviceView.Version/Update`, Task 5 `UpdateState`, `Agent.RequestUpdate`.
- Produces: `shell.InfoPage` (Wails servisi): `State() InfoState`, `RequestUpdate()`; olay `"info:state"`. `InfoState{Version, Teacher, TeacherVersion, State, Percent, Error string; CanRequest bool}`.

Metinler (aynen):
- Öğretmen: "Bu bilgisayar", "Sürüm {v}", "Güncel", "Yeni sürüm hazır: {v}", "Güncelleme dosyası seç…", "Bu bilgisayarı güncelle", "Kurulum bitince programı yeniden açın.", "Öğrencileri güncelle", "{n} güncel, {m} eski sürümde", "Bir öğrenci daha yeni sürümde ({v}). Bu bilgisayarı güncelleyin."
- Öğrenci bildirimi: kurulum başlamadan sağ altta mevcut bildirim penceresiyle (`Notice`) "Program güncelleniyor, birkaç saniye kapanacak" gösterilir; `Apply` bundan sonra çağrılır.
- Öğrenci: "Sürüm {v}", "Öğretmen: {ad} ({v})", "Güncel", "Öğretmen daha yeni sürümde", "Güncelleme alınıyor %{p}", "Güncelleme kuruluyor, program birkaç saniye kapanacak", "Son güncelleme başarısız: {hata}", "Öğretmenden güncelleme iste", "Bu taşınabilir sürüm kendini güncellemez. Öğretmenden yeni Ogrenci.exe dosyasını alın."

- [ ] **Step 1:** Arayüz testleri (`frontend/src/teacher/info.test.ts`): `{n} güncel, {m} eski sürümde` metnini `Students` haritasından üreten saf işlev; `Newest > Own` iken uyarı.
- [ ] **Step 2:** Kodu yaz; her `.svelte` dosyasını `svelte-autofixer` ile denetle.
- [ ] **Step 3:** `make test` (svelte-check 0 uyarı) ve `make dev linux` ile iki sayfayı gözle denetle.
- [ ] **Step 4: Commit.** `git commit -m "Öğretmen ve öğrenci bilgi sayfaları"`

### Task 8: Sürüm, belgeler, son denetim

**Files:**
- Modify: `internal/config/config.go`, `build/info.json`, `build/kurulum.json`, `build/sinif.exe.manifest`, `build/kurulum.exe.manifest`, `frontend/package.json`, `frontend/package-lock.json` (sürüm `0.10.0`), `CLAUDE.md`, `README.md`, `docs/kurulum.md`
- Create: `docs/superpowers/specs/2026-12-22-0.10-notlar.md`

- [ ] **Step 1:** Sürümü her yerde `0.10.0` yap.
- [ ] **Step 2:** `CLAUDE.md`: "Hiçbir dosya açılmaz, çalıştırılmaz" kuralına istisna (yalnızca yayın anahtarıyla imzalı, daha yeni sürüm, yalnızca `SinifGuncelle` görevince, `Stage` ile yönetici klasöründe denetlendikten sonra); güncelleme mesajlarının dondurulduğu; Komutlar'a `make yayin-anahtari`, `make guncelleme`; Bilinen sınırlar'a "yayın anahtarı kaybolursa uzaktan güncelleme biter", "0.9.4 ve öncesi bir kez elle güncellenir", "yayın anahtarını ele geçiren bütün öğrenci bilgisayarlarında yönetici olarak program çalıştırabilir".
- [ ] **Step 3:** `docs/kurulum.md`'ye "Uzaktan güncelleme" bölümü (öğretmen adımları, öğrenci bilgi penceresi, taşınabilir sürüm, ilk elle güncelleme); `README.md` özellik tablosuna satır ve komutlar.
- [ ] **Step 4:** Gerçek Windows'ta denenmesi gerekenler listesiyle notlar dosyası.
- [ ] **Step 5:** `make check` ve `make test windows` → hatasız.
- [ ] **Step 6: Commit.** `git commit -m "0.10: uzaktan güncelleme"`
