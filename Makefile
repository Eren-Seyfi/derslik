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
MODE_FLAG = -X derslik/internal/config.BuildMode=$(BUILD_MODE)

# Bu bilgisayar ve burada çalışan deneme programı.
HOST := $(if $(filter Darwin,$(shell uname -s)),macos,linux)
ifeq ($(HOST),macos)
DEV_BIN := bin/macos/sinif-dev-$(if $(filter arm64,$(shell uname -m)),arm64,amd64)
else
DEV_BIN := bin/sinif-dev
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
.PHONY: yardim help build test dev check windows kurulum mode syso bindings frontend \
	build-linux build-windows build-macos test-linux test-windows test-macos vet-windows test-frontend \
	dev-linux dev-windows dev-macos dev-run dev-teacher dev-student dev-pair $(WORDS)

ifneq ($(WORDS),)
$(WORDS):
	@:
else
# bin/ altında yalnızca kurulumsuz çalışan iki dosya kalır.
windows: build-windows
endif

yardim help:
	@echo "make build [linux] [windows] [macos]   derler (platformsuz: windows)"
	@echo "make test  [linux] [windows] [macos]   sınar (platformsuz: bu bilgisayar + Windows kod denetimi)"
	@echo "make dev   [linux] [windows] [macos]   deneme programını derler ve açar (platformsuz: yalnızca derler)"
	@echo
	@echo "make windows                kurulumsuz bin/Ogretmen.exe ve bin/Ogrenci.exe"
	@echo "make kurulum                kurulum dosyası bin/kurulum/SinifKurulum.exe"
	@echo "make check                  test + windows + kurulum"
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
GO_MACOS = CGO_ENABLED=0 GOOS=darwin GOARCH=$(1) go build -tags $(DEV_TAGS),purego -o bin/macos/sinif-dev-$(1) .

build: $(or $(PLATFORMS:%=build-%),build-windows)

build-linux: frontend
ifneq ($(HOST),linux)
	$(error Linux programı yalnızca Linux'ta derlenir (GTK ve WebKitGTK gerekir))
endif
	go build -tags $(DEV_TAGS) -o bin/sinif-dev .

build-windows: frontend mode syso
	rm -f bin/*.exe
	$(call GO_PORTABLE,teacher) -o bin/Ogretmen.exe .
	$(call GO_PORTABLE,student) -o bin/Ogrenci.exe .

build-macos: frontend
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
	$(call GO_PORTABLE,teacher) -o bin/gelistirme/Ogretmen.exe .
	$(call GO_PORTABLE,student) -o bin/gelistirme/Ogrenci.exe .
	@echo "*** GELİŞTİRME SÜRÜMÜ: bin/gelistirme/ klasörünü Windows bilgisayara kopyalayıp açın. Okullara dağıtmayın. ***"

ifeq ($(HOST),macos)
dev-macos: build-macos dev-run
else
dev-macos: build-macos
	@echo "macOS programı burada açılamaz: bin/macos/ klasörünü Mac'e kopyalayın."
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

# Kurulum dosyası bin/kurulum/ altına çıkar. Kurulum programı iki kez derlenir:
# boş hali kaldir.exe, dolu hali SinifKurulum.exe olur. Ara dosyalar payload'da kalmaz.
kurulum: frontend mode syso
	wails3 generate syso -arch amd64 -icon build/icon.ico -manifest build/kurulum.exe.manifest -info build/kurulum.json -out cmd/setup/rsrc_windows_amd64.syso
	rm -f $(PAYLOAD)/*.exe
	rm -rf bin/kurulum
	mkdir -p bin/kurulum
	$(GO_WINDOWS) -o bin/kurulum/kaldir.exe ./cmd/setup
	mv bin/kurulum/kaldir.exe $(PAYLOAD)/kaldir.exe
	$(GO_WINDOWS) -o $(PAYLOAD)/sinif.exe .
	if [ -f $(WEBVIEW2) ]; then cp $(WEBVIEW2) $(PAYLOAD)/webview2.exe; fi
	$(GO_WINDOWS) -o bin/kurulum/SinifKurulum.exe ./cmd/setup
	rm -f $(PAYLOAD)/*.exe
	@[ -f $(WEBVIEW2) ] || echo "UYARI: WebView2 eklenmedi ($(WEBVIEW2) yok). WebView2'si olmayan bilgisayara kurulum yapılamaz."

check: test build-windows kurulum
