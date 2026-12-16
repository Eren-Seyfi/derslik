# Geliştirme: make dev-teacher / make dev-student / make dev-pair
# Windows:    make windows  (Windows'a kopyalanacak klasör: bin/kurulum)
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
	go vet . ./internal/...
	CGO_ENABLED=1 go test -race . ./internal/...
	go test -tags $(DEV_TAGS) ./internal/config
	cd frontend && npm test --silent

windows: frontend
	wails3 generate syso -arch amd64 -icon build/icon.ico -manifest build/sinif.exe.manifest -info build/info.json -out rsrc_windows_amd64.syso
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags production -ldflags "-s -w -H windowsgui" -o bin/sinif.exe .
	rm -rf bin/kurulum && mkdir bin/kurulum
	cp bin/sinif.exe scripts/Kur.cmd scripts/windows-test-setup.ps1 bin/kurulum/

check: test windows
