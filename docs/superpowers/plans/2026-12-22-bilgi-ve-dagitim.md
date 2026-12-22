# Bilgi penceresi ve dağıtım dosyaları Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** **Bilgi** penceresi hatayı bir kez gösterir; son güncelleme, son kontrol, sonraki kontrol zamanlarını ve sürüm notlarını gösterir; program açıkken 6 saatte bir GitHub'a bakar; `make build windows` taşınabilir exe'lerle kurulum dosyasını birlikte, `Sinif-<Rol>-<sürüm>-<işletim sistemi>-<mimari>` adlarıyla üretir.

**Architecture:** `internal/online` sürüm notlarını (`body`) da okur. `teacher/online.go` kontrolü bir döngüye çevirir (`RunChecks`), her kontrolün zamanını ve hatasını tutar, `OnlineView`'e zamanları (Unix ms) ve notları ekler. Arayüzde küçük saf yardımcılar (`info.ts`) hangi hatanın nerede görüneceğine ve pencerenin ne zaman çıkacağına karar verir. Makefile ad üretimini tek bir değişkende toplar.

**Tech Stack:** Go 1.27.5, Wails v3.1.0, Svelte 5, GNU make, `gh`.

**Spec:** `docs/superpowers/specs/2026-12-22-bilgi-ve-dagitim-design.md`

## Global Constraints

- Arayüz Türkçe, kod adları İngilizce. Yeni bağımlılık yok.
- Kontrol aralığı 6 saat (`Service.checkEvery`, testte kısaltılır). Açılıştaki kontrol otomatik kurabilir; sonrakiler yalnızca haber verir. İndirme veya kurulum sürerken kontrol atlanır.
- Kontrol hatasının arayüz metni sabit: "GitHub'a ulaşılamadı"; ayrıntı yalnızca loga.
- Sürüm notu en çok 8 KiB (`online.MaxNotes = 8 << 10`); fazlası kesilir, sonuna "…" eklenir; geçersiz UTF-8 kesilmez (rune sınırında). Arayüzde düz metin (`{notes}`, `{@html}` asla), `white-space: pre-wrap`.
- Zamanlar arayüze Unix milisaniye (`int64`, 0 = yok) olarak gider; arayüzde `when.ts`'teki `seen()` ile yazılır.
- Güncelleme dosyasının adı `Sinif-<v>.sinifguncelleme` değişmez. Kurulumun içindeki `sinif.exe` ve güncellemenin içindeki `SinifKurulum.exe` değişmez.
- Dosya adları: `Sinif-Ogretmen-<v>-windows-amd64.exe`, `Sinif-Ogrenci-<v>-windows-amd64.exe`, `Sinif-Kurulum-<v>-windows-amd64.exe`, `Sinif-<v>-linux-<arch>-deneme`, `Sinif-<v>-macos-<arch>-deneme`. Linux ve macOS GitHub'a konmaz.
- Sürüm numarası bu planda değişmez.
- Commit'ler `main`'e, her biri kullanıcının onayıyla; plan sonunda tek commit önerilir.

## Review Focus

1. GitHub notu HTML ya da betik içerir (`<img onerror=…>`): arayüzde metin olarak görünür, çalışmaz. → Task 4 (yalnızca `{}` ile, `{@html}` yok; autofixer ve gözle denetim).
2. Bilgisayar uykudan uyanır, 6 saatlik tik kaçar: "Sonraki kontrol" geçmişte bir zaman gösterebilir; döngü bir sonraki tikte kontrol eder. Kabul edilebilir; `NextCheck` son kontrol + 6 saat olarak kalır. → Task 2 testi aralığı sınar.
3. Açıkken yapılan kontrol otomatik kipte kurmaya kalkar ve dersi bozar. → Task 2 `TestLaterCheckNeverInstalls`.
4. Kurulum sürerken 6 saatlik kontrol durumu "available"a çevirip izlemeyi bozar. → Task 2 `TestCheckSkippedWhileInstalling`.
5. Eski adlı dosyalar `bin/`'de kalır, `make yayinla` yanlış dosyayı yükler. → Task 5: derleme eski adları siler; `make -n yayinla` dört yeni adı listeler.

---

### Task 1: `internal/online`: sürüm notları

**Files:** Modify `internal/online/online.go`, `internal/online/online_test.go`

**Interfaces:**
- Produces: `Latest.Notes string`; `const MaxNotes = 8 << 10`.

- [ ] **Step 1: Failing tests**
  - `TestLatestNotes`: `body: "Yenilikler\n- a"` → `l.Notes == "Yenilikler\n- a"`.
  - `TestLatestNotesCut`: `body` 9000 kez "ş" → `utf8.ValidString(l.Notes)`, `len(l.Notes) <= MaxNotes+len("…")`, `strings.HasSuffix(l.Notes, "…")`.
- [ ] **Step 2:** `go test ./internal/online/` → FAIL.
- [ ] **Step 3:** `answer`'a `Body string \`json:"body"\``; `func cutNotes(s string) string` rune sınırında keser.
- [ ] **Step 4:** `go test -race ./internal/online/` → PASS.

### Task 2: Öğretmen: kontrol döngüsü, zamanlar, notlar

**Files:** Modify `internal/teacher/online.go`, `internal/teacher/online_test.go`, `internal/teacher/server.go` (ServerConfig), `internal/teacher/service.go`

**Interfaces:**
- Consumes: `online.Latest.Notes`.
- Produces:
  - `ServerConfig.ProgramFile string`: çalışan programın dosyası (son güncelleme zamanının yedeği); "" = yok.
  - `Service.checkEvery time.Duration` (NewService'te `6 * time.Hour`).
  - `onlineState`'e `checkedAt time.Time`, `checkErr string`, `notes, notesVersion string`.
  - `OnlineView`'e: `Checks bool` (kontrol açık: `Releases != nil`), `CheckedAt int64`, `NextCheck int64` (`CheckedAt` 0 değilse `+ checkEvery`), `CheckError string`, `UpdatedAt int64`, `Notes string`, `NotesVersion string`. JSON adları küçük harfle başlar.
  - `func (s *Service) RunChecks()` (`//wails:ignore`): `s.checkOnline(true)`, sonra `checkEvery` aralıklı `s.checkOnline(false)`; `s.ctx` bitince döner.
  - `func (s *Service) checkOnline(atStart bool)`: bugünkü `CheckOnline` gövdesi. Başta faz `Downloading` ya da `Installing` ise hiçbir şey yapmaz. Her durumda `checkedAt = now`. Hata: `checkErr = "GitHub'a ulaşılamadı"`, faz ve notlar değişmez. Başarı: `checkErr = ""`, `notes/notesVersion` = gelen sürümün. Yeni değilse faz `None` (ama `Failed` ise korunur). Yeniyse faz `Available` (`Failed` ve aynı sürümse `Failed` korunur). Otomatik kurulum yalnızca `atStart`.
  - `CheckOnline()` kaldırılır; testler `checkOnline(true)` çağırır.
  - `func updatedAt(result, own, program string) time.Time`: sonuç dosyası `Version == own && Error == ""` ise `At`; yoksa `program`'ın `ModTime`'ı; yoksa sıfır.
- [ ] **Step 1: Failing tests** (mevcut testlerde `CheckOnline()` → `check(true)`):
  - `TestCheckRecordsTimes`: başarılı kontrol → `CheckedAt` şimdiye 1 sn yakın, `NextCheck == CheckedAt + 6h` (ms), `CheckError == ""`, `Checks`.
  - `TestCheckFailureRecorded`: `Latest` hatası → `CheckedAt` dolu, `CheckError == "GitHub'a ulaşılamadı"`, faz değişmez.
  - `TestNotesOfNewerAndOwn`: yeni sürüm notu "yeni" → `Notes == "yeni"`, `NotesVersion == newer`; sonra `latest.Version = config.Version`, notu "bu" → `checkOnline(false)` → `Notes == "bu"`, faz `None`.
  - `TestLaterCheckNeverInstalls`: otomatik açık, `checkOnline(false)` → faz `Available`, görev çağrılmadı, indirme yok.
  - `TestCheckSkippedWhileInstalling`: `checkOnline(true)` + otomatik + görev dosyayı almaz (izleme uzun) → `Installing`; `checkOnline(false)` → hâlâ `Installing`, `CheckedAt` değişmedi.
  - `TestRunChecksRepeats`: `checkEvery = 20ms`, `go RunChecks()`, 150 ms içinde `Latest` en az 3 kez çağrıldı (sayaç `fakeReleases`'e eklenir); `svc.Close()` sonrası sayaç artmaz.
  - `TestUpdatedAt`: sonuç dosyası kendi sürümünde hatasız → onun `At`'ı; hatalı ya da başka sürüm → program dosyasının zamanı (`os.Chtimes` ile ayarlı); ikisi yok → sıfır.
  - `TestChecksOff`: `Releases == nil` → `Checks == false`, `NextCheck == 0`.
- [ ] **Step 2:** `go test ./internal/teacher/` → FAIL.
- [ ] **Step 3:** Uygula.
- [ ] **Step 4:** `go test -race ./internal/teacher/` → PASS.

### Task 3: Kabuk

**Files:** Modify `internal/shell/teacher.go`

- [ ] **Step 1:** `onStarted(app, func() { go svc.RunChecks() })`; `ProgramFile`: `os.Executable()` (hata olursa ""). 
- [ ] **Step 2:** `go vet ./internal/shell/` ve `GOOS=windows go vet -tags production ./internal/shell/` → temiz.

### Task 4: Arayüz

**Files:**
- Create: `frontend/src/teacher/Notes.svelte`
- Modify: `frontend/src/teacher/info.ts`, `info.test.ts`, `Info.svelte`, `UpdatePrompt.svelte`, `TeacherApp.svelte`; bağlar (`make bindings`)

**Interfaces:**
- Consumes: Task 2'nin `OnlineView` alanları.
- Produces (`info.ts`, bağlardan import yok):
  - `showPrompt(view: {phase: string; auto: boolean; latest: string} | undefined, dismissed: string): boolean`: `dismissed === view.latest` ise false; `failed` ise true; değilse `!auto && (available || downloading)`.
  - `computerError(view: {phase: string; error: string; lastFailure: string} | undefined): string`: `failed` ve `error` doluysa `error`; değilse `lastFailure` doluysa `"Son güncelleme başarısız: " + lastFailure`; değilse "".
  - `checkLines(view: {checks: boolean; checkedAt: number; nextCheck: number; checkError: string; updatedAt: number}, now?: number): string[]`: `updatedAt` > 0 ise `"Son güncelleme: " + seen(updatedAt)`; `checks` false ise `"Güncelleme kontrolü bu sürümde kapalı"`; `checkedAt` > 0 ise `"Son kontrol: " + seen(checkedAt)` (+ `" (" + checkError + ")"`) ve `"Sonraki kontrol: " + seen(nextCheck)`; hiç kontrol olmadıysa `"Henüz kontrol edilmedi"`. (`seen` `./when`'den; `info.ts` artık onu import eder.)
- [ ] **Step 1: Failing tests** (`info.test.ts`):
  - `showPrompt`: mevcut durumlar `dismissed = ""` ile; `available` + `dismissed === latest` → false; `available` + `dismissed` eski sürüm → true; `failed` + `dismissed === latest` → false.
  - `computerError`: failed+error → error; failed+error+lastFailure → yalnızca error; none+lastFailure → "Son güncelleme başarısız: x"; hiçbiri → "".
  - `checkLines`: kapalı; hiç kontrol yok; başarılı (iki satır + son güncelleme); başarısız (parantezli neden). Zamanlar `now` ile aynı gün seçilir, beklenen "HH:MM" biçimi `seen()` ile üretilir.
- [ ] **Step 2:** `cd frontend && npm test` → FAIL.
- [ ] **Step 3:** Uygula.
  - `Notes.svelte`: props `{ text: string; title: string }`; `<h4>{title}</h4><div class="notes">{text}</div>`; `.notes { white-space: pre-wrap; max-height: 9rem; overflow: auto; … }`. `text` boşsa hiçbir şey çizmez.
  - `UpdatePrompt.svelte`: açıklamanın altında `<Notes title="Yeni sürümde" text={view.notesVersion === view.latest ? view.notes : ""} />`; `room.error` satırı kaldırılır, hata yalnızca `view.error`.
  - `TeacherApp.svelte`: `dismissed = $state("")`; `onclose={() => (dismissed = room.online?.latest ?? "")}`.
  - `Info.svelte`: `let errorFrom = $state<"students" | "computer" | "">("")`; `act(command, from)` `errorFrom`'u ayarlar. "Bu bilgisayar": `checkLines(online)` satırları (`.soft`), tek hata satırı `computerError(online) || (errorFrom === "computer" ? room.error : "")`, notlar: yeni sürüm varsa `title="Yeni sürümde"`, `notesVersion === view.own` ise `title="Bu sürümde"`. Eski `online.error` ve `lastFailure` satırları kaldırılır. "Öğrenciler": `room.error` yalnızca `errorFrom === "students"`.
- [ ] **Step 4:** `npm test` → PASS; `make frontend` (svelte-check `--fail-on-warnings`) → exit 0; değişen her `.svelte` autofixer'da temiz; hiçbir dosyada `{@html` yok (`grep -rn "@html" frontend/src` boş).

### Task 5: Makefile: adlar ve tek komut

**Files:** Modify `Makefile`

**Interfaces:**
- Produces: `ARCH := $(shell go env GOARCH)`; `NAME = Sinif-$(1)$(VERSION)-$(2)-$(3)` gibi tek ad üreticisi (rolsüz adlar için `$(1)` boş). Değişkenler: `TEACHER_EXE`, `STUDENT_EXE`, `SETUP_EXE` (`bin/` altında), `LINUX_BIN`, `MACOS_BIN` (`$(1)` mimari).

- [ ] **Step 1:**
  - `SETUP` makrosu kurulum dosyasını `$(1)/SinifKurulum.exe` yerine verilen tam ada yazar (`$(3)`); `kaldir.exe` ara adı değişmez.
  - `build-windows`: `rm -f bin/*.exe bin/kurulum bin/Ogretmen.exe …` (eski adlar ve `bin/kurulum/` silinir), iki taşınabilir exe ve WebView2'li kurulum (`evet`) `bin/` altına yeni adlarla.
  - `windows` → yalnızca iki exe; `kurulum` → yalnızca kurulum; ikisi yeni adlarla `bin/`'de.
  - `check: test build-windows`.
  - `build-linux`: `bin/Sinif-$(VERSION)-linux-$(ARCH)-deneme`; `build-macos`: `bin/Sinif-$(VERSION)-macos-{arm64,amd64}-deneme`; eski `bin/sinif-dev` ve `bin/macos/` silinir. `DEV_BIN` yeni adları kullanır.
  - `dev-windows`: `bin/gelistirme/Sinif-Ogretmen-$(VERSION)-windows-amd64.exe` ve öğrenci karşılığı.
  - `guncelleme`: güncelleme dosyası `bin/guncelleme/Sinif-$(VERSION).sinifguncelleme` (adı aynı); WebView2'siz kurulum `bin/guncelleme/Sinif-Kurulum-$(VERSION)-windows-amd64.exe`.
  - `yayinla`: `$(MAKE) windows` ve `$(MAKE) guncelleme`, sonra `gh release create` dört dosya: iki taşınabilir exe, `bin/guncelleme/` altındaki kurulum ve güncelleme dosyası.
  - Yardım metni yeni adlarla.
- [ ] **Step 2:** `make build windows BUILD_MODE=production` → `ls bin/*.exe` tam olarak üç yeni ad; `bin/kurulum` yok. `make build linux` → `bin/Sinif-<v>-linux-amd64-deneme` çalıştırılabilir. `make build macos` → iki `-deneme` dosyası. `make -n yayinla NOT=x BUILD_MODE=production` → `gh release create` satırında dört yeni ad.
- [ ] **Step 3:** `make dev linux` derlemesi (açmadan: `make dev`) yeni adı üretir.

### Task 6: Belgeler ve son denetim

**Files:** Modify `README.md`, `docs/kurulum.md`, `CLAUDE.md`; Create `docs/superpowers/specs/2026-12-22-bilgi-ve-dagitim-notlar.md`

- [ ] **Step 1:** README: dosya tablosu ve komut tablosu yeni adlarla; "Linux ve macOS yalnızca deneme: ekranı yakalamaz, girdi göndermez, GitHub'a konmaz".
- [ ] **Step 2:** `docs/kurulum.md`: her `SinifKurulum.exe` → `Sinif-Kurulum-<sürüm>-windows-amd64.exe` (komut tablosunda da tam ad); `Ogretmen.exe`/`Ogrenci.exe` → yeni taşınabilir adlar; **Bilgi**'deki zamanlar, notlar ve 6 saatlik kontrol anlatılır.
- [ ] **Step 3:** CLAUDE.md: komut listesi yeni adlarla; kural satırına "Açılışta ve 6 saatte bir bakar; açıkken bulunan sürüm yalnızca haber verilir, otomatik kurulum yalnızca açılışta." Notlar dosyası listeye.
- [ ] **Step 4:** `make check` ve `make test windows` → exit 0.
