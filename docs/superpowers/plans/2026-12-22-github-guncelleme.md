# GitHub'dan güncelleme Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Öğretmen programı her açılışta GitHub'daki son sürüme bakar, yeni sürümü sorarak ya da (Otomatik güncelleme açıksa) sormadan indirir ve yönetici sorusu çıkarmadan kurar; program yeni sürümle yeniden açılır.

**Architecture:** Yeni `internal/online` paketi GitHub Releases'ten son sürümü okur ve dosyayı indirir; imzaya dokunmaz. Öğretmen paketi indirileni 0.10'daki `chooseUpdate` ile saklar, `teacher\gelen-guncelleme`'ye bırakır ve `SinifGuncelle` görevini (SYSTEM) başlatır. Görev 0.10'daki `setup.Stage` yolunu öğretmen rolünde de izler ve kurulumu `/S /RESULT= /AC` ile başlatır; kurulum bitince kullanıcı yetkisiyle çalışan `SinifAc` görevi programı yeniden açar.

**Tech Stack:** Go 1.27.5 (`net/http`, `encoding/json`, `os.Root`), Wails v3.1.0, Svelte 5, schtasks XML, `gh` (yalnızca `make yayinla`).

**Spec:** `docs/superpowers/specs/2026-12-22-github-guncelleme-design.md`

## Global Constraints

- Arayüz metinleri Türkçe, kod adları İngilizce. Yeni Go veya npm bağımlılığı yok; yalnızca standart kütüphane.
- İnternete yalnızca öğretmen programı çıkar. Öğrenci paketine ve `internal/student`'a `internal/online` girmez.
- İstek: `GET {API}/repos/{repo}/releases/latest`, `Accept: application/vnd.github+json`, `User-Agent: sinif/<config.Version>`. İstekte başka bilgi yok.
- Depo `config.UpdateRepo = "Eren-Seyfi/derslik"` (`var`, `-X` ile değişebilir). Boşsa denetim yok. `config.DevBuild` (Linux `sinifdev`) denetlemez.
- Yanıt gövdesi en çok 1 MiB. Varlık adı tam olarak `Sinif-<sürüm>.sinifguncelleme`; sürüm `release.Valid`. Varlık boyutu `0 < size <= release.MaxSize`. Adres ve yönlendirmeler yalnızca `https`, en çok 5 yönlendirme.
- Zaman aşımı: bağlantı 10 sn, sürüm sorgusu toplam 15 sn, indirme toplam 10 dk. Hata sessizdir: loglanır, açılır pencere çıkmaz.
- İndirilen dosyanın imzalı başlığındaki sürüm, varlık adındaki sürümle aynı olmalı. Doğrulama 0.10'daki `chooseUpdate` → `checkUpdate` (`release.Verify`, `release.Check`).
- Ders, yayın, kilit veya dosya gönderimi sürerken kurulum başlamaz (`Server.updateBusy`).
- Otomatik kip hiçbir yönetici sorusu (UAC) açmaz. UAC yedeği yalnızca kullanıcı bir düğmeye bastığında ve görev yoksa kullanılır.
- SYSTEM hiçbir pencere açmaz. Program yeniden `SinifAc` görevi (Users grubu, `LeastPrivilege`, tetikleyicisiz, argümansız) ile açılır; kurulum onu yalnızca `/AC` ile ve öğretmen rolünde çalıştırır.
- Ayar dosyası `teacher\ayarlar.json`: `{"autoUpdate": bool}`, yoksa kapalı.
- Öğretmenin sonuç dosyası `ProgramData\Sinif\son-guncelleme.json` (veri kökü, yalnızca yönetici yazar, kullanıcı okur: `acl.File`).
- Taşınabilir sürüm denetler, yalnızca haber verir; Releases sayfası `https://github.com/<repo>/releases/latest` metin olarak gösterilir.
- Sürüm 0.11.0.
- Commit yalnızca kullanıcının onayıyla atılır; görevlerdeki commit adımları önerilen ara noktalardır.

## Review Focus

1. GitHub kötü niyetli ya da bozuk yanıt verir (dev JSON, varlık adı `../x`, `http://` adres, boyut 0 ya da 10 GiB, yönlendirme `http`'ye): hiçbir şey indirilmez ya da saklanmaz, açılış etkilenmez. → Task 1 testleri.
2. İndirilen dosya imzasız, başka anahtarla imzalı, eski, adıyla başlığı farklı sürüm ya da yarıda kesik: `teacher\guncelleme`'de bir önceki geçerli dosya kalır, `.yeni-*` ve geçici dosyalar silinir. → Task 4 testleri.
3. Öğretmen bilgisayarındaki bir kullanıcı `teacher\gelen-guncelleme`'ye sahte dosya ya da bağlantı (link) koyup `SinifGuncelle`'yi başlatır: 0.10'daki `Stage` öğrenciyle aynı biçimde reddeder; sonuç yalnızca imzalı dosyada yazılır. → Task 2 testi (`updatePaths` öğretmen yolu) ve mevcut `apply_test.go`.
4. Otomatik kip açıkken internet yok, GitHub 403 (istek sınırı) ya da görev yok: açılış beklemez, UAC çıkmaz, **Bilgi**'de neden görünür. → Task 4 testleri.
5. Güncelleme indirilirken öğretmen ders başlatır: indirme biter, kurulum başlamaz, durum "available" olur ve **Bilgi**'de düğme kalır. → Task 4 testi.

---

### Task 1: `internal/online`: son sürüm ve indirme

**Files:**
- Create: `internal/online/online.go`, `internal/online/online_test.go`

**Interfaces:**
- Produces:
  - `type Source struct { API string; Repo string; Client *http.Client }`
  - `func GitHub(repo string) Source`: `API = "https://api.github.com"`, Client `NewClient()`.
  - `func NewClient() *http.Client`: `Proxy: http.ProxyFromEnvironment`, dial 10 sn, TLS el sıkışma 10 sn, `CheckRedirect` yalnızca `https` ve en çok 5.
  - `type Latest struct { Version, URL string; Size int64 }`
  - `func (s Source) Latest(ctx context.Context) (Latest, error)`: 15 sn kendi zaman aşımıyla.
  - `func (s Source) Download(ctx context.Context, l Latest, w io.Writer, progress func(done int64)) error`: tam `l.Size` bayt yazmazsa hata.
  - `func (s Source) Page() string`: `https://github.com/<repo>/releases/latest`.
  - `var ErrNoRelease` (varlık yok / taslak) ve `ErrBadRelease` (biçim dışı).

- [ ] **Step 1: Failing tests** (`httptest.NewTLSServer`, `Source{API: srv.URL, Repo: "a/b", Client: srv.Client()}`; `CheckRedirect` testlerde de `NewClient`'tan alınır):
  - `TestLatestPicksUpdateAsset`: varlıklar `SinifKurulum.exe` ve `Sinif-0.11.0.sinifguncelleme` (size 1234) → `Latest{"0.11.0", <url>, 1234}`; istek yolu `/repos/a/b/releases/latest`, `User-Agent` `sinif/` ile başlar.
  - `TestLatestRefuses`: tablo: varlık yok → `ErrNoRelease`; `Sinif-../x.sinifguncelleme`, `Sinif-1.2.sinifguncelleme`, size 0, size `release.MaxSize+1`, `http://` URL, bozuk JSON, 1 MiB'tan büyük gövde → `ErrBadRelease`; durum 403 → hata (ikisi de değil, ama nil değil).
  - `TestDownloadExactSize`: 1000 bayt sunulur, `Size: 1000` → yazılan 1000 bayt, `progress` son çağrısı 1000. `Size: 999` ve `Size: 1001` → hata.
  - `TestDownloadRefusesPlainRedirect`: 302 `Location: http://…` → hata.
- [ ] **Step 2:** `go test ./internal/online/` → FAIL (paket yok).
- [ ] **Step 3:** Uygula. JSON alanları: `draft`, `prerelease`, `assets[].name`, `assets[].size`, `assets[].browser_download_url`. Taslak ya da ön sürüm → `ErrNoRelease`. Gövde `io.LimitReader(body, 1<<20+1)`, fazlası `ErrBadRelease`. İndirmede `io.Copy(w, io.LimitReader(body, l.Size+1))` ve sayım.
- [ ] **Step 4:** `go test -race ./internal/online/` → PASS.
- [ ] **Step 5: Commit** `online: GitHub'dan son sürüm ve indirme`.

### Task 2: Kurulum: öğretmende güncelleme görevi, `SinifAc`, `/AC`

**Files:**
- Modify: `internal/setup/plan.go`, `internal/setup/plan_test.go` (yoksa var olan test dosyası), `internal/setup/apply.go`, `internal/setup/apply_test.go`, `internal/setup/apply_windows.go`, `internal/setup/setup_windows.go`, `cmd/setup/main_windows.go`, `internal/config/config.go`

**Interfaces:**
- Consumes: `updateTaskXML`, `taskFile`, `taskSDDL`, `Stage`, `WriteResult` (0.10).
- Produces:
  - `Args.Reopen bool` (`/AC`); `ParseArgs` hatası: `/AC` yalnızca `/S` ile ve `/UNINSTALL` olmadan → "/AC yalnızca sessiz kurulumda kullanılır."
  - `const openTaskName = "SinifAc"`, `func openTaskXML(exe string) []byte`.
  - `func updatePaths(data string, role config.Role) (inbox, result string, reopen bool)`: öğrenci `data\student\gelen-guncelleme\gelen.sinifguncelleme`, `data\student\son-guncelleme.json`, false; öğretmen `data\teacher\gelen-guncelleme\gelen.sinifguncelleme`, `data\son-guncelleme.json`, true.
  - `removals(..., keepTeacher=true)` ayrıca `data\teacher\gelen-guncelleme` ve `data\son-guncelleme.json`'u siler.

- [ ] **Step 1: Failing tests**
  - `TestParseArgsReopen`: `/S /AC` → `Reopen`; `/AC` tek başına ve `/S /UNINSTALL /AC` → hata.
  - `TestOpenTaskXML`: UTF-16 çözülünce `<GroupId>S-1-5-32-545</GroupId>`, `<RunLevel>LeastPrivilege</RunLevel>`, `<Command>` içinde exe, `<Triggers` yok, `--background` yok, `taskSDDL` var; exe yolundaki `&` kaçışlı.
  - `TestUpdatePaths`: iki rol için yukarıdaki üç değer (`filepath.Join` ile).
  - `TestRemovalsKeepTeacher`: yeni iki yol listede, `teacher\identity.json` değil.
- [ ] **Step 2:** `go test ./internal/setup/` → FAIL.
- [ ] **Step 3:** Uygula.
  - `ApplyUpdate`: rol denetimini kaldır (`Role == ""` ise hata); yollar `updatePaths`'ten. Öğretmende `exec.Command(exe, "/S", "/RESULT="+result, "/AC")`. Sonuç yazıldıktan sonra öğretmen rolünde `acl.File(result)` (yalnızca okuma).
  - `cmd/setup`: başarılı sessiz kurulumdan sonra `args.Reopen && role == teacher` ise `s.Reopen()`; `Setup.Reopen()` `schtasks /Run /TN SinifAc` çalıştırır, hatayı yalnızca loglar.
  - `setUpTeacher`: taşınabilir değilse `acl.SharedDir(teacher\gelen-guncelleme)`, `createTask(updateTaskName, …)`, `createTask(openTaskName, openTaskXML(exe))`. Kaldırma döngüsü `openTaskName`'i de siler.
  - `updateTaskXML` açıklaması "öğretmenden ya da GitHub'dan gelen" olarak düzelir.
- [ ] **Step 4:** `go test -race ./internal/setup/` ve `GOOS=windows go vet ./internal/setup/ ./cmd/setup/` → PASS.
- [ ] **Step 5: Commit** `Kurulum: öğretmende güncelleme görevi ve yeniden açma`.

### Task 3: Öğretmen: ayarlar, güncellemeyi göreve bırakma, sonuç

**Files:**
- Create: `internal/teacher/settings.go`, `internal/teacher/stage.go`, `internal/teacher/stage_test.go`
- Modify: `internal/teacher/update.go`, `internal/teacher/server.go` (ServerConfig), `internal/teacher/update_test.go`

**Interfaces:**
- Produces:
  - `type Settings struct { AutoUpdate bool \`json:"autoUpdate"\` }`; `func loadSettings(dir string) Settings` (yoksa ya da bozuksa sıfır); `func saveSettings(dir string, s Settings) error` (`config.WriteJSON`, `ayarlar.json`).
  - `func stageUpdate(dir string, u *updateFile, key ed25519.PublicKey) error`: `dir\gelen-guncelleme` (`openUpdateDir` gibi bağlantıyı reddeder, yoksa `0o755` ile oluşturur) içine `os.Root` ile `.gelen-<rand>` `O_EXCL` yazar, kopyayı `release.Verify` ile denetler, başlık `u.h`'ye eşit değilse siler; sonra `gelen.sinifguncelleme` üzerine `root.Rename`.
  - `ServerConfig.RunUpdateTask func() error` (nil = görev yok) ve `ServerConfig.UpdateResult string` (öğretmenin sonuç dosyası, boş = yok).
  - `func installFile(cfg ServerConfig, busy string, u *updateFile, interactive bool) error` (paket fonksiyonu; Task 4 parolasız da çağırır): `busy != ""` ise `errBusyInstall` ("Ders, yayın, kilit veya dosya gönderimi sürerken güncelleme kurulmaz."); `stageUpdate` + `RunUpdateTask`; görev hatası ve `interactive` ise 0.10'daki `installer` + `RunInstaller` yedeği; değilse hatayı döner.
  - `Server.InstallUpdate()` → `installFile(s.cfg, s.busy(), u, true)`; `func (s *Server) busy() string` `mu` altında `updateBusy()` döner.
  - `func lastFailure(path, own string) string`: sonuç dosyası okunur; `Error != ""` ve `release.Newer(Version, own)` ise `Error`, değilse "".
  - `UpdateView.LastFailure string \`json:"lastFailure"\``.
- [ ] **Step 1: Failing tests**
  - `TestStageUpdate`: imzalı 0.11.0 dosya seçilir → `gelen.sinifguncelleme` var, içeriği aynı, `.gelen-*` kalmadı.
  - `TestStageUpdateRefusesLink` (yalnızca Unix): `gelen-guncelleme` bir symlink → hata, hedefe yazılmadı.
  - `TestStageUpdateChangedFile`: `u.path` başka imzalı sürümle değiştirilir → hata, `gelen.sinifguncelleme` yok.
  - `TestInstallUsesTask`: `RunUpdateTask` çağrılır, `RunInstaller` çağrılmaz.
  - `TestInstallFallsBackOnlyWhenAsked`: `RunUpdateTask` hata → `InstallUpdate()` `RunInstaller`'ı çağırır; `installFile(cfg, "", u, false)` çağırmaz ve hatayı döner.
  - `TestInstallRefusedWhileBusy`: ders açıkken `installFile` → `errBusyInstall`, görev çağrılmaz.
  - `TestSettingsRoundTrip` ve bozuk JSON → sıfır değer.
  - `TestLastFailure`: daha yeni sürümde hata → metin; eski sürüm ya da hatasız → "".
- [ ] **Step 2:** `go test ./internal/teacher/ -run 'Stage|Install|Settings|LastFailure'` → FAIL.
- [ ] **Step 3:** Uygula. `updateDir()` paket düzeyinde `updateDir(dir string) string` olur (Task 4 Service'ten de kullanır).
- [ ] **Step 4:** `go test -race ./internal/teacher/` → PASS.
- [ ] **Step 5: Commit** `Öğretmen: güncelleme görevle kurulur, ayar dosyası`.

### Task 4: Öğretmen: açılışta denetim, açılır pencere durumu, otomatik kip

**Files:**
- Create: `internal/teacher/online.go`, `internal/teacher/online_test.go`
- Modify: `internal/teacher/service.go`, `internal/teacher/server.go`

**Interfaces:**
- Consumes: `online.Latest`, `chooseUpdate`, `installFile`, `loadSettings`/`saveSettings`, `lastFailure` (Task 1, 3).
- Produces:
  - `type Releases interface { Latest(context.Context) (online.Latest, error); Download(context.Context, online.Latest, io.Writer, func(int64)) error; Page() string }`; `ServerConfig.Releases Releases` (nil = denetim yok).
  - `type OnlinePhase string`: `OnlineNone = ""`, `OnlineAvailable = "available"`, `OnlineDownloading = "downloading"`, `OnlineInstalling = "installing"`, `OnlineFailed = "failed"`.
  - `type OnlineView struct { Phase OnlinePhase; Latest string; Percent int; Error string; Auto bool; Portable bool; Page string; LastFailure string }` (json adları küçük harfle).
  - `func (s *Service) CheckOnline()`: `Releases` nil ise döner. `Latest` → `release.Newer(Latest, config.Version)` değilse `OnlineNone`. Yenise `OnlineAvailable`; `Auto && !Portable` ise `installOnline(false)`. Her durum değişiminde `cfg.OnChange()`.
  - `func (s *Service) InstallOnline() error` → `installOnline(true)`; yalnızca `Available` ya da `Failed`'dan başlar, aksi halde "Güncelleme zaten sürüyor.".
  - `installOnline(interactive bool)`: busy ise (`s.server != nil` ve `server.busy() != ""`) `Available`'da kalır ve busy metnini döner; `os.CreateTemp` → `Download` (yüzde değişince `OnChange`, en çok yüzde başına bir) → `chooseUpdate(updateDir(cfg.Dir), tmp, …)` → başlık sürümü ≠ `Latest` ise `Failed` "İndirilen dosyanın sürümü beklenenden farklı." → server açıksa `server.update` yenilenir → `installFile(cfg, busy, u, interactive)` (busy, server yoksa "") → `OnlineInstalling`. Hata → `OnlineFailed`, `Error = protocol.ShortReason(err.Error())`. Geçici dosya her durumda silinir.
  - `func (s *Service) OnlineView() OnlineView` (parolasız da çalışır).
  - `func (s *Service) SetAutoUpdate(on bool) error`.
  - `Service` bir `ctx`/`cancel` tutar; `Close` iptal eder, `CheckOnline` ve indirme bu ctx'i kullanır.
- [ ] **Step 1: Failing tests** (sahte `Releases`; anahtar ve dosya 0.10 testlerindeki yardımcılarla üretilir):
  - `TestCheckOnlineNewer`: 0.99.0 → `Phase == "available"`, `Latest == "0.99.0"`, indirme çağrılmadı.
  - `TestCheckOnlineSameOrError`: aynı sürüm ve `Latest` hatası → `OnlineNone`, `OnChange` paniği yok.
  - `TestAutoInstallsAtStart`: `ayarlar.json` `autoUpdate: true` → `RunUpdateTask` bir kez, `Phase == "installing"`, `RunInstaller` çağrılmadı.
  - `TestAutoNeverAsksForAdmin`: auto + `RunUpdateTask` hata → `Failed`, `RunInstaller` çağrılmadı.
  - `TestInstallOnlineWrongVersion`: varlık adı 0.99.0, dosya 0.98.0 imzalı → `Failed`, görev çağrılmadı.
  - `TestInstallOnlineUnsigned`: başka anahtar → `Failed`; `updateDir`'de önceden seçilmiş geçerli dosya duruyor.
  - `TestInstallOnlineBusy`: açık server'da ders başlatılmış → `InstallOnline` busy hatası, `Phase == "available"`, görev çağrılmadı.
  - `TestPortableOnlyTells`: `Portable` + auto → `Available`, indirme yok; `OnlineView().Page` dolu.
  - `TestSetAutoUpdate`: `SetAutoUpdate(true)` → `OnlineView().Auto`, dosyada kalıcı.
- [ ] **Step 2:** `go test ./internal/teacher/ -run 'Online|Auto|Portable'` → FAIL.
- [ ] **Step 3:** Uygula.
- [ ] **Step 4:** `go test -race ./internal/teacher/` → PASS.
- [ ] **Step 5: Commit** `Öğretmen: açılışta GitHub'a bakar, otomatik güncelleme`.

### Task 5: Kabuk ve yayınlama

**Files:**
- Modify: `internal/config/config.go`, `internal/shell/teacher.go`, `internal/shell/update_windows.go`, `internal/shell/update_other.go`, `Makefile`

**Interfaces:**
- Consumes: `online.GitHub`, `ServerConfig.Releases/RunUpdateTask/UpdateResult`, `Service.CheckOnline`, `onStarted` (`internal/shell/started.go`).
- Produces: `config.UpdateRepo`; `func updateResultPath(opts config.Options) string` (taşınabilirde ""; kurulu sürümde `filepath.Join(filepath.Dir(opts.TeacherDir()), config.UpdateResult)`); `make yayinla`.

- [ ] **Step 1:** `runTeacher`: `!config.DevBuild && config.UpdateRepo != ""` ise `Releases: online.GitHub(config.UpdateRepo)`; taşınabilir değilse `RunUpdateTask: startUpdateTask`; `UpdateResult: updateResultPath(opts)`. `app` kurulduktan sonra `onStarted(app, func() { go svc.CheckOnline() })`.
- [ ] **Step 2:** Makefile:
  - `guncelleme` hedefi `bin/guncelleme/SinifKurulum.exe`'yi artık silmez.
  - `yayinla: guncelleme`: `BUILD_MODE` `production` değilse durur ("GitHub'a yalnızca production sürüm yüklenir."); `command -v gh` yoksa durur; `gh release view v$(VERSION)` başarılıysa durur ("v$(VERSION) zaten yayında."); `NOT` boşsa durur; sonra `gh release create v$(VERSION) bin/guncelleme/Sinif-$(VERSION).sinifguncelleme bin/guncelleme/SinifKurulum.exe --title "Sınıf $(VERSION)" --notes "$(NOT)"`.
  - CLAUDE.md'deki komut tablosuna `make yayinla NOT="…"` eklenir (Task 7).
- [ ] **Step 3:** `make test` ve `GOOS=windows go vet ./...` (Makefile'daki Windows vet yolu) → PASS. `make -n yayinla` çıktısında `gh release create` satırı var.
- [ ] **Step 4: Commit** `Kabuk: açılışta GitHub denetimi; make yayinla`.

### Task 6: Arayüz: açılır pencere, şerit, otomatik güncelleme anahtarı

**Files:**
- Create: `frontend/src/teacher/UpdatePrompt.svelte`
- Modify: `frontend/src/teacher/classroom.svelte.ts`, `frontend/src/teacher/TeacherApp.svelte`, `frontend/src/teacher/Info.svelte`, `frontend/src/teacher/info.ts`, `frontend/src/teacher/info.test.ts`, bindings (`wails3 generate bindings`, Makefile'daki yol)

**Interfaces:**
- Consumes: `Service.OnlineView`, `Service.InstallOnline`, `Service.SetAutoUpdate`, `OnlineView`, `OnlinePhase` (Task 4).
- Produces:
  - `Classroom.online = $state.raw<OnlineView>()`, her `refresh`'te (her aşamada) `Service.OnlineView()` ile.
  - `info.ts`: `export function showPrompt(v: OnlineView | undefined, dismissed: boolean): boolean`: `!dismissed && !!v && !v.auto && (v.phase === "available" || v.phase === "downloading" || v.phase === "failed")`. Taşınabilirde de `available` için true.

- [ ] **Step 1: Failing tests** (`info.test.ts`): `showPrompt` için: undefined → false; available → true; available+dismissed → false; auto+available → false; installing → false; failed → true; downloading → true.
- [ ] **Step 2:** `make test` arayüz testleri → FAIL.
- [ ] **Step 3:** Uygula.
  - `UpdatePrompt.svelte` (paylaşılan `Dialog`): başlık "Yeni sürüm var: {latest}". Metin: "Program kapanıp yeni sürümle yeniden açılacak. Öğrenciler bağlandıklarında kendiliğinden güncellenir." Düğmeler **Sonra** (yalnızca kapatır, `dismissed = true`) ve **Güncelle** (`room.run(() => Service.InstallOnline())`). İndirirken "İndiriliyor… %{percent}" ve düğmeler kapalı. `failed`'da hata metni `role="alert"`, **Güncelle** "Yeniden dene" olur. Taşınabilirde metin "Taşınabilir sürüm kendini güncellemez. Yeni Ogretmen.exe dosyasını şu adresten indirin:" + `page` (seçilebilir metin), tek düğme **Kapat**.
  - `TeacherApp.svelte`: `dismissed` yerel `$state`; `showPrompt(room.online, dismissed)` ise `UpdatePrompt` hem giriş ekranında hem açıkken gösterilir. `room.online?.phase === "installing"` ise üstte şerit: "Güncelleniyor, program yeniden açılacak."
  - `Info.svelte` "Bu bilgisayar" bölümü: taşınabilir değilse anahtar (`<input type="checkbox" role="switch">` + etiket "Otomatik güncelleme", altında küçük metin "Yeni sürüm açılışta sormadan kurulur."), değişince `Service.SetAutoUpdate`. `room.online.phase` `available`/`failed` ise "Yeni sürüm var: {latest}" ve **Güncelle**. `room.update.lastFailure` doluysa "Son güncelleme başarısız: {lastFailure}". 0.10'daki "Kurulum bitince programı yeniden açın." metinleri "Program kapanıp yeniden açılacak." olur.
- [ ] **Step 4:** `make test` (svelte-check dahil, `make frontend`) → PASS; değişen her `.svelte` dosyası `mcp__svelte__svelte-autofixer` ile temiz.
- [ ] **Step 5: Commit** `Arayüz: yeni sürüm penceresi ve otomatik güncelleme`.

### Task 7: Sürüm 0.11.0, belgeler, son denetim

**Files:**
- Modify: `internal/config/config.go`, `build/info.json`, `build/kurulum.json`, `build/sinif.exe.manifest`, `build/kurulum.exe.manifest`, `frontend/package.json`, `frontend/package-lock.json`, sürümü sabit yazan testler (`grep -rln 0.10.0` listesindeki `_test.go`/`.test.ts` dosyaları yalnızca "bu programın sürümü" anlamında kullananlar), `CLAUDE.md`, `README.md`, `docs/kurulum.md`
- Create: `docs/superpowers/specs/2026-12-22-0.11-notlar.md`

- [ ] **Step 1:** Sürümü 0.11.0 yap. Testlerde 0.10.0'ı "eski sürüm" olarak kullananlar değişmez; `config.Version`'a bağlı olanlar değişir. `make test` → PASS.
- [ ] **Step 2:** CLAUDE.md:
  - Durum satırı: "GitHub'dan güncelleme; sürüm 0.11.0", notlar listesine `2026-12-22-0.11-notlar.md`.
  - Komutlara `make yayinla NOT="…"`.
  - Kural: "Tek internet bağlantısı: öğretmen programı açılışta `config.UpdateRepo`'nun son GitHub Release'ine HTTPS ile bakar ve güncelleme dosyasını indirir (`internal/online`). İstekte sürüm dışında bilgi yoktur; öğrenci internete çıkmaz. İndirilen dosya yalnızca yayın anahtarıyla doğrulanınca saklanır."
  - Güncelleme kuralına: öğretmen de `SinifGuncelle` ile kurulur; `teacher\gelen-guncelleme`; kurulum `/AC` ile `SinifAc`'ı (Users, en düşük yetki) çalıştırır; otomatik kip UAC açmaz.
  - Bilinen sınırlar: GitHub okulun IP adresini görür; öğretmen bilgisayarında iki oturum açıksa program ikisinde de açılabilir; 0.10'dan 0.11'e bir kez elle; Windows'un vekil sunucu (proxy) ayarı okunmaz, yalnızca `HTTPS_PROXY` ortam değişkeni (bkz. planın sonundaki not).
- [ ] **Step 3:** Notlar dosyası: ne yapıldı, uygulayanın kararları (Ruling satırları), gerçek Windows'ta denenecekler: `SinifGuncelle`'nin öğretmeni kurması, `SinifAc` ile kullanıcı adına yeniden açılma, okul ağında GitHub erişimi ve vekil sunucu, otomatik kipte UAC çıkmaması.
- [ ] **Step 4:** `docs/kurulum.md`: "Güncelleme" bölümüne GitHub denetimi, **Otomatik güncelleme** anahtarı ve okulun güvenlik duvarında `api.github.com`, `github.com`, `objects.githubusercontent.com` adreslerine izin gereği. README'ye `make yayinla`.
- [ ] **Step 5:** `make check` ve `make test windows` → ikisi de exit 0 (WebView2 ve `build/yayin.pub` uyarıları beklenir). Çıktının son satırları kaydedilir.
- [ ] **Step 6: Commit** `0.11: GitHub'dan güncelleme`.

---

## Not: vekil sunucu

Go'nun `http.ProxyFromEnvironment`'ı Windows'un sistem vekil ayarını okumaz. Okullarda vekil sunucu yaygınsa bu, GitHub'a erişimi engeller. Bu plan `ProxyFromEnvironment` kullanır ve sınırı belgeye yazar; Windows'un vekil ayarını okumak (WinHTTP) ayrı bir iş olarak, gerçek okul ağında sorun görülürse yapılır.
