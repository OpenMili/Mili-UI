.PHONY: web-dev web-build test-go build-linux release-linux build-windows build-all

VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null || echo dev)
PANEL_REPO ?= OpenMili/Mili-UI
LDFLAGS := -s -w -X github.com/openmili/openmili-vpn/internal/config.Version=$(VERSION) -X github.com/openmili/openmili-vpn/internal/updates.DefaultRepo=$(PANEL_REPO)

web-dev:
	cd web && pnpm dev

web-build:
	cd web && pnpm build

test-go: web-build
	CGO_ENABLED=0 go test -v ./...

build-linux: web-build
	VERSION="$(VERSION)" PANEL_REPO="$(PANEL_REPO)" sh deploy/build-linux.sh bin

release-linux: web-build
	VERSION="$(VERSION)" PANEL_REPO="$(PANEL_REPO)" sh deploy/build-linux.sh dist/mili-release
	python3 deploy/package-linux.py dist/mili-release dist/mili-release --edition both
	cd dist/mili-release && sha256sum mili-*.tar.gz >> checksums.txt && sha256sum -c checksums.txt

build-windows: web-build
	mkdir -p bin
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/openmili-panel.exe ./cmd/openmili-panel
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/openmili-partner-hub.exe ./cmd/openmili-partner-hub

build-all: build-linux build-windows
