# Geliştirme: make dev-teacher / make dev-student / make dev-pair
# Windows:    make windows  (Windows'a kopyalanacak tek dosya: bin/SinifKurulum.exe)
DEV_TAGS := sinifdev
DATA     := .devdata
.NOTPARALLEL:
.PHONY: bindings frontend dev dev-teacher dev-student dev-pair test check windows

bindings:
	wails3 generate bindings -ts -silent -f "-tags=$(DEV_TAGS)" . ./internal/shell

frontend/node_modules: frontend/package.json
	cd frontend && npm install --no-audit --no-fund && touch node_modules

frontend: bindings frontend/node_modules
	cd frontend && npm run check && npm run build && touch dist/.gitkeep

dev: frontend
	go build -tags $(DEV_TAGS) -o bin/sinif-dev .

dev-teacher:
	bin/sinif-dev --role=teacher --data-dir=$(DATA)/ogretmen
dev-student:
	bin/sinif-dev --role=student --data-dir=$(DATA)/$(or $(PC),pc1)
dev-pair:
	bin/sinif-dev --role=student --data-dir=$(DATA)/$(or $(PC),pc1) --pair

test:
	go vet . ./cmd/... ./internal/...
	GOOS=windows go vet -tags production . ./cmd/... ./internal/...
	CGO_ENABLED=1 go test -race . ./internal/...
	go test -tags $(DEV_TAGS) ./internal/config
	cd frontend && npm test --silent

GO_WINDOWS := CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags production -ldflags "-s -w -H windowsgui"
PAYLOAD    := cmd/setup/payload
# Microsoft'un "Evergreen Standalone Installer x64" dosyası. Repoya girmez; kurulum belgesine bakın.
WEBVIEW2   := build/webview2/MicrosoftEdgeWebView2RuntimeInstallerX64.exe

# Kurulum programı iki kez derlenir: boş hali kaldir.exe, dolu hali SinifKurulum.exe olur.
windows: frontend
	wails3 generate syso -arch amd64 -icon build/icon.ico -manifest build/sinif.exe.manifest -info build/info.json -out rsrc_windows_amd64.syso
	wails3 generate syso -arch amd64 -icon build/icon.ico -manifest build/kurulum.exe.manifest -info build/kurulum.json -out cmd/setup/rsrc_windows_amd64.syso
	$(GO_WINDOWS) -o bin/sinif.exe .
	rm -f $(PAYLOAD)/*.exe
	$(GO_WINDOWS) -o bin/kaldir.exe ./cmd/setup
	mv bin/kaldir.exe $(PAYLOAD)/kaldir.exe
	cp bin/sinif.exe $(PAYLOAD)/sinif.exe
	if [ -f $(WEBVIEW2) ]; then cp $(WEBVIEW2) $(PAYLOAD)/webview2.exe; fi
	$(GO_WINDOWS) -o bin/SinifKurulum.exe ./cmd/setup
	rm -f $(PAYLOAD)/*.exe
	rm -rf bin/kurulum
	@[ -f $(WEBVIEW2) ] || echo "UYARI: WebView2 eklenmedi ($(WEBVIEW2) yok). WebView2'si olmayan bilgisayara kurulum yapılamaz."

check: test windows
