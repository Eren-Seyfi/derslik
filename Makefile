# Komutların listesi: make yardim
#
#   make build|test|dev [linux] [windows] [macos]
#
# Platformlar boşlukla veya virgülle ayrılır. Okullara giden program yalnızca
# Windows içindir; Linux ve macOS programları sahte ekranla çalışan deneme
# programlarıdır ve hep sinifdev etiketiyle derlenir.
DEV_TAGS := sinifdev
DATA     := .devdata
# make'in kendi PC değişkeni vardır (Pascal derleyicisi); burada öğrencinin adıdır.
PC       := pc1

# Windows derlemelerinin kipi .env'deki BUILD_MODE'dan gelir (bkz. .env.example).
-include .env
BUILD_MODE ?= production
ifeq ($(filter $(BUILD_MODE),production development),)
$(error BUILD_MODE "$(BUILD_MODE)" olamaz: production veya development yazın)
endif
# Güncelleme dosyalarını imzalayan yayın anahtarı. Özel yarısı repoya girmez;
# açık yarısı build/yayin.pub'dadır ve her derlemeye gömülür.
RELEASE_KEY ?= $(HOME)/.config/sinif/yayin-anahtari
RELEASE_PUB := $(shell cat build/yayin.pub 2>/dev/null)
KEY_FLAG    := -X derslik/internal/release.PublicKey=$(RELEASE_PUB)
VERSION     := $(shell sed -n 's/^var Version = "\(.*\)"/\1/p' internal/config/config.go)
MODE_FLAG = -X derslik/internal/config.BuildMode=$(BUILD_MODE) $(KEY_FLAG)

# Dosya adları: Sinif-<Rol>-<sürüm>-<işletim sistemi>-<mimari>. Linux ve macOS
# programları yalnızca denemedir ve adlarında bunu söyler.
WIN_NAME    = $(VERSION)-windows-amd64.exe
TEACHER_EXE = Sinif-Ogretmen-$(WIN_NAME)
STUDENT_EXE = Sinif-Ogrenci-$(WIN_NAME)
SETUP_EXE   = Sinif-Kurulum-$(WIN_NAME)
# bin/update/ GitHub'a yüklenenin aynısıdır (Wails updater standardı:
# https://wails.io/guides/updater/): dosyalar GitHub'daki adlarıyla, yanlarında
# SHA256SUMS ve imzalı manifest.json. Güncelleme dosyasının adı kurulu
# programlarda gömülüdür (GitHub'da bu adı ararlar); değişmez. Buradaki kurulum
# WebView2'sizdir. Manifest'te ilk Windows dosyası kurulumdur.
UPDATE_DIR    = bin/update
UPDATE_FILE   = Sinif-$(VERSION).sinifguncelleme
RELEASE_FILES = $(SETUP_EXE) $(TEACHER_EXE) $(STUDENT_EXE) $(UPDATE_FILE)
UPDATE_REPO  := $(shell sed -n 's/^var UpdateRepo = "\(.*\)"/\1/p' internal/config/config.go)
RELEASE_URL   = https://github.com/$(UPDATE_REPO)/releases/download/v$(VERSION)/
LINUX_BIN   = bin/Sinif-$(VERSION)-linux-$(ARCH)-deneme
MACOS_BIN   = bin/Sinif-$(VERSION)-macos-$(1)-deneme

# Bu bilgisayar ve burada çalışan deneme programı.
HOST := $(if $(filter Darwin,$(shell uname -s)),macos,linux)
ARCH := $(shell go env GOARCH)
ifeq ($(HOST),macos)
DEV_BIN = $(call MACOS_BIN,$(if $(filter arm64,$(shell uname -m)),arm64,amd64))
else
DEV_BIN = $(LINUX_BIN)
endif

# "make build linux" make için iki hedeftir. İlk kelime build, test veya dev ise
# kalanlar hedef değil platformdur; "windows" o zaman kendi hedefini çalıştırmaz.
comma := ,
PLATFORMS :=
ifneq ($(filter build test dev,$(firstword $(MAKECMDGOALS))),)
WORDS     := $(wordlist 2,$(words $(MAKECMDGOALS)),$(MAKECMDGOALS))
PLATFORMS := $(sort $(subst $(comma), ,$(WORDS)))
ifneq ($(filter-out linux windows macos,$(PLATFORMS)),)
$(error "$(filter-out linux windows macos,$(PLATFORMS))" bir platform değil. Örnek: make $(firstword $(MAKECMDGOALS)) linux windows macos)
endif
endif

.DEFAULT_GOAL := yardim
.NOTPARALLEL:
.PHONY: yardim help build test dev check windows kurulum portable-windows setup-windows update yayinla yayin-anahtari mode syso bindings frontend \
	build-linux build-windows build-macos test-linux test-windows test-macos vet-windows test-frontend \
	dev-linux dev-windows dev-macos dev-run dev-teacher dev-student dev-pair $(WORDS)

ifneq ($(WORDS),)
$(WORDS):
	@:
else
windows: portable-windows
kurulum: setup-windows
endif

yardim help:
	@echo "make build [linux] [windows] [macos]   derler (platformsuz: windows)"
	@echo "make test  [linux] [windows] [macos]   sınar (platformsuz: bu bilgisayar + Windows kod denetimi)"
	@echo "make dev   [linux] [windows] [macos]   deneme programını derler ve açar (platformsuz: yalnızca derler)"
	@echo
	@echo "make build windows          bin/ altında üç dosya: taşınabilir öğretmen ve öğrenci, kurulum"
	@echo "                              $(TEACHER_EXE)"
	@echo "                              $(STUDENT_EXE)"
	@echo "                              $(SETUP_EXE)"
	@echo "make windows                yalnızca iki taşınabilir dosya"
	@echo "make kurulum                yalnızca kurulum dosyası"
	@echo "make check                  test + build windows"
	@echo "make yayin-anahtari         güncellemeleri imzalayan anahtarı bir kez oluşturur"
	@echo "make update                 bin/update/: GitHub'a yüklenecek her şey, SHA256SUMS ve imzalı manifest.json"
	@echo "make yayinla NOT=\"…\"       güncellemeyi GitHub Release olarak yayınlar (gh gerekir)"
	@echo "make dev-teacher            derlenmiş deneme programı: öğretmen"
	@echo "make dev-student PC=pc2     derlenmiş deneme programı: öğrenci"
	@echo "make dev-pair PC=pc2        derlenmiş deneme programı: eşleştirme penceresi"
	@echo
	@echo "Windows derleme kipi (.env): $(BUILD_MODE)"

# Geliştirme sürümü okullara dağıtılmamalı; derlerken açıkça söylenir.
mode:
ifeq ($(BUILD_MODE),development)
	@echo "*** GELİŞTİRME SÜRÜMÜ derleniyor (BUILD_MODE=development). Okullara dağıtmayın. ***"
else
	@echo "Yayın sürümü derleniyor (BUILD_MODE=production)."
endif

bindings:
	wails3 generate bindings -ts -silent -f "-tags=$(DEV_TAGS)" . ./internal/shell

frontend/node_modules: frontend/package.json
	cd frontend && npm install --no-audit --no-fund && touch node_modules

frontend: bindings frontend/node_modules
	cd frontend && npm run check && npm run build && touch dist/.gitkeep

syso:
	wails3 generate syso -arch amd64 -icon build/icon.ico -manifest build/sinif.exe.manifest -info build/info.json -out rsrc_windows_amd64.syso

## Derleme

GO_WINDOWS = CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags production -ldflags "-s -w -H windowsgui $(MODE_FLAG)"
# Kurulumsuz çalışan kopya: rol dosyanın içindedir.
GO_PORTABLE = CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags production -ldflags "-s -w -H windowsgui $(MODE_FLAG) -X derslik/internal/config.PortableRole=$(1)"
# Wails'in macOS'taki cgo'suz (purego, deneysel) arka ucu: Linux'ta da derlenir.
GO_MACOS = CGO_ENABLED=0 GOOS=darwin GOARCH=$(1) go build -tags $(DEV_TAGS),purego -ldflags "$(KEY_FLAG)" -o $(call MACOS_BIN,$(1)) .

build: $(or $(PLATFORMS:%=build-%),build-windows)

build-linux: frontend
ifneq ($(HOST),linux)
	$(error Linux programı yalnızca Linux'ta derlenir (GTK ve WebKitGTK gerekir))
endif
	rm -f bin/sinif-dev bin/Sinif-*-linux-*-deneme
	go build -tags $(DEV_TAGS) -ldflags "$(KEY_FLAG)" -o $(LINUX_BIN) .

# Okullara giden üç dosya birlikte. Eski adlı dosyalar kalmaz.
build-windows: portable-windows setup-windows

portable-windows: frontend mode syso
	rm -f bin/Ogretmen.exe bin/Ogrenci.exe bin/Sinif-Ogretmen-*.exe bin/Sinif-Ogrenci-*.exe
	$(call GO_PORTABLE,teacher) -o bin/$(TEACHER_EXE) .
	$(call GO_PORTABLE,student) -o bin/$(STUDENT_EXE) .

setup-windows: frontend mode syso
	rm -rf bin/kurulum
	rm -f bin/Sinif-Kurulum-*.exe
	$(call SETUP,bin,evet,$(SETUP_EXE))
	@[ -f $(WEBVIEW2) ] || echo "UYARI: WebView2 eklenmedi ($(WEBVIEW2) yok). WebView2'si olmayan bilgisayara kurulum yapılamaz."
	@[ -n "$(RELEASE_PUB)" ] || echo "UYARI: build/yayin.pub yok; bu program uzaktan güncelleme almaz (make yayin-anahtari)."

build-macos: frontend
	rm -rf bin/macos
	rm -f bin/Sinif-*-macos-*-deneme
	$(call GO_MACOS,arm64)
	$(call GO_MACOS,amd64)

## Sınama

test: $(or $(PLATFORMS:%=test-%),test-$(HOST) vet-windows)

test-linux: test-frontend
ifneq ($(HOST),linux)
	$(error Linux testleri yalnızca Linux'ta çalışır)
endif
	go vet . ./cmd/... ./internal/...
	CGO_ENABLED=1 go test -race . ./internal/...
	go test -tags $(DEV_TAGS) ./internal/config

vet-windows:
	GOOS=windows go vet -tags production . ./cmd/... ./internal/...

# Windows testleri Wine'da çalışır. Wine dosya sahibini "Yöneticiler" olarak
# saklamaz; ikinci kez hazırlanan öğrenci klasörünü bekleyen test bu yüzden atlanır.
WINE_SKIP := TestRemovedStudentIsRejected
WINE_ENV   = WINEPREFIX=$(CURDIR)/$(DATA)/wine WINEDEBUG=-all WINEDLLOVERRIDES="mscoree,mshtml="

test-windows: vet-windows
ifeq ($(shell command -v wine),)
	@echo "UYARI: wine yok; Windows kodu yalnızca denetlendi, testleri ÇALIŞTIRILMADI."
else
	mkdir -p $(DATA)
	$(WINE_ENV) wineboot -u
	$(WINE_ENV) CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -exec wine -tags production -skip '$(WINE_SKIP)' ./internal/...
endif

test-macos: test-frontend
	CGO_ENABLED=0 GOOS=darwin go vet -tags purego . ./internal/...
ifeq ($(HOST),macos)
	CGO_ENABLED=0 go test -tags purego . ./internal/...
else
	@echo "UYARI: macOS testleri yalnızca Mac'te çalışır; burada kod denetlendi, testler ÇALIŞTIRILMADI."
endif

test-frontend: frontend/node_modules
	cd frontend && npm test --silent

## Deneme

dev: $(or $(PLATFORMS:%=dev-%),build-$(HOST))

dev-linux: build-linux dev-run

# WebView2 Wine'da yoktur: Windows programı burada açılamaz. .env ne derse desin
# geliştirme kipidir ve yayın dosyalarıyla karışmasın diye ayrı klasöre çıkar.
dev-windows: override BUILD_MODE := development
dev-windows: frontend syso
	mkdir -p bin/gelistirme
	rm -f bin/gelistirme/*.exe
	$(call GO_PORTABLE,teacher) -o bin/gelistirme/$(TEACHER_EXE) .
	$(call GO_PORTABLE,student) -o bin/gelistirme/$(STUDENT_EXE) .
	@echo "*** GELİŞTİRME SÜRÜMÜ: bin/gelistirme/ klasörünü Windows bilgisayara kopyalayıp açın. Okullara dağıtmayın. ***"

ifeq ($(HOST),macos)
dev-macos: build-macos dev-run
else
dev-macos: build-macos
	@echo "macOS programı burada açılamaz: bin/ altındaki -macos- dosyasını Mac'e kopyalayın."
endif

# Öğretmen ve bir öğrenci yan yana. Öğretmen kapanınca öğrenci de kapanır.
dev-run:
	@$(DEV_BIN) --role=teacher --data-dir=$(DATA)/ogretmen & t=$$!; \
	$(DEV_BIN) --role=student --data-dir=$(DATA)/$(PC) & s=$$!; \
	trap 'kill $$t $$s 2>/dev/null' EXIT; trap 'exit 130' INT TERM; wait $$t

dev-teacher:
	$(DEV_BIN) --role=teacher --data-dir=$(DATA)/ogretmen
dev-student:
	$(DEV_BIN) --role=student --data-dir=$(DATA)/$(PC)
dev-pair:
	$(DEV_BIN) --role=student --data-dir=$(DATA)/$(PC) --pair

## Kurulum dosyası

PAYLOAD    := cmd/setup/payload
# Microsoft'un "Evergreen Standalone Installer x64" dosyası. Repoya girmez; kurulum belgesine bakın.
WEBVIEW2   := build/webview2/MicrosoftEdgeWebView2RuntimeInstallerX64.exe

# Kurulum dosyası $(1)/$(3) olur; $(2) "evet" ise WebView2'yi de içerir.
# Kurulum programı iki kez derlenir: boş hali kaldir.exe, dolu hali kurulum
# dosyası olur. Ara dosyalar payload'da kalmaz. Güncellemenin içinde adı yine
# SinifKurulum.exe'dir (cmd/release dosya adını saklamaz).
define SETUP
	wails3 generate syso -arch amd64 -icon build/icon.ico -manifest build/kurulum.exe.manifest -info build/kurulum.json -out cmd/setup/rsrc_windows_amd64.syso
	rm -f $(PAYLOAD)/*.exe
	mkdir -p $(1)
	$(GO_WINDOWS) -o $(1)/kaldir.exe ./cmd/setup
	mv $(1)/kaldir.exe $(PAYLOAD)/kaldir.exe
	$(GO_WINDOWS) -o $(PAYLOAD)/sinif.exe .
	if [ "$(2)" = evet ] && [ -f $(WEBVIEW2) ]; then cp $(WEBVIEW2) $(PAYLOAD)/webview2.exe; fi
	$(GO_WINDOWS) -o $(1)/$(3) ./cmd/setup
	rm -f $(PAYLOAD)/*.exe
endef

## Uzaktan güncelleme

# Bir kez çalıştırılır. Anahtarı yedekleyin: kaybolursa uzaktan güncelleme biter.
yayin-anahtari:
	@if [ -e "$(RELEASE_KEY)" ]; then echo "Anahtar zaten var: $(RELEASE_KEY)"; exit 1; fi
	go run ./cmd/release anahtar "$(RELEASE_KEY)" > build/yayin.pub
	@echo "Yayın anahtarı: $(RELEASE_KEY). Yedekleyin ve repoya koymayın."
	@echo "Açık anahtar build/yayin.pub'a yazıldı; repoya ekleyin. Bundan sonraki derlemeler güncelleme alır."

# Yayınlanacak her şey bin/update/'e. NOT verilirse manifest'e sürüm notu olur.
# Sonunda iki bağımsız denetim: sha256sum -c ve Wails'in kendi doğrulayıcısı.
update: portable-windows
	@[ -f "$(RELEASE_KEY)" ] || { echo "Yayın anahtarı yok: $(RELEASE_KEY). make yayin-anahtari ile oluşturun ve yedekleyin."; exit 1; }
	@[ -n "$(RELEASE_PUB)" ] || { echo "build/yayin.pub yok: güncellenen program sonraki güncellemeyi alamazdı."; exit 1; }
	rm -rf bin/guncelleme bin/update
	$(call SETUP,$(UPDATE_DIR),hayir,$(SETUP_EXE))
	go run ./cmd/release paketle -key "$(RELEASE_KEY)" -version $(VERSION) -mode $(BUILD_MODE) -in $(UPDATE_DIR)/$(SETUP_EXE) -out $(UPDATE_DIR)/$(UPDATE_FILE)
	cp bin/$(TEACHER_EXE) bin/$(STUDENT_EXE) $(UPDATE_DIR)/
	go run ./cmd/release liste -key "$(RELEASE_KEY)" -version $(VERSION) -url $(RELEASE_URL) -notes "$(NOT)" -dir $(UPDATE_DIR) $(RELEASE_FILES)
	cd $(UPDATE_DIR) && sha256sum --check --quiet SHA256SUMS
	wails3 updater verify -manifest $(UPDATE_DIR)/manifest.json -publickey "$$(xxd -r -p build/yayin.pub | base64 -w0)"

# GitHub Release: bin/update/'in tamamı. Güncelleme dosyası (öğretmen programları
# onu bulur), WebView2'siz kurulum, iki taşınabilir dosya, SHA256SUMS ve
# manifest.json. Linux ve macOS denemeleri konmaz. make yayinla NOT="ne değişti"
yayinla:
	@[ "$(BUILD_MODE)" = production ] || { echo "GitHub'a yalnızca production sürüm yüklenir (.env'deki BUILD_MODE=$(BUILD_MODE))."; exit 1; }
	@[ -n "$(NOT)" ] || { echo 'Sürüm notu gerekli: make yayinla NOT="ne değişti"'; exit 1; }
	@command -v gh >/dev/null || { echo "gh (GitHub CLI) yok."; exit 1; }
	@! gh release view v$(VERSION) >/dev/null 2>&1 || { echo "v$(VERSION) zaten yayında."; exit 1; }
	$(MAKE) update
	gh release create v$(VERSION) $(addprefix $(UPDATE_DIR)/,$(RELEASE_FILES) SHA256SUMS manifest.json) \
		--title "Sınıf $(VERSION)" --notes "$(NOT)"

check: test build-windows
