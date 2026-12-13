.PHONY: test integration m1 bench
test:
	go test ./...
integration:
	go test -count=1 -tags integration ./tests/integration ./internal/browser
m1:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o bin/abchrome-m1 ./cmd/abchrome
bench:
	go test -bench=. -benchmem ./internal/filter

.PHONY: stress
stress:
	AB_STRESS=1 go test -count=1 -v -tags integration -run '^TestStress$$' ./internal/browser

.PHONY: linux-ui
linux-ui:
	go build -trimpath -tags gtk -o bin/abchrome-linux ./cmd/abchrome-linux

.PHONY: deb
deb: linux-ui
	go build -trimpath -o bin/abchrome ./cmd/abchrome
	bash scripts/package-deb.sh

.PHONY: windows-ui
windows-ui:
	mkdir -p bin
	sed "s/@VERSION@/$$(cat VERSION)/" windows/app.manifest > bin/app.manifest
	go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest bin/app.manifest -ico windows/abchrome.ico -o cmd/abchrome-windows/icon_windows_amd64.syso
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-H windowsgui" -o bin/abchrome-windows.exe ./cmd/abchrome-windows
