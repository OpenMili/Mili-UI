.PHONY: web-dev web-build test-go build-linux build-windows build-all

VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null || echo dev)
PANEL_REPO ?= Hmily-01/Mili-sing-box-ui
LDFLAGS := -s -w -X github.com/openmili/openmili-vpn/internal/config.Version=$(VERSION) -X github.com/openmili/openmili-vpn/internal/updates.DefaultRepo=$(PANEL_REPO)

web-dev:
	cd web && pnpm dev

web-build:
	cd web && pnpm build

test-go: web-build
	CGO_ENABLED=0 go test -v ./...

build-linux: web-build
	mkdir -p bin
	set -e; for target in amd64 arm64 386 armv7; do \
		arch=$$target; if [ "$$target" = armv7 ]; then arch=arm; fi; \
		for app in openmili-panel openmili-partner-hub; do \
			CGO_ENABLED=0 GOOS=linux GOARCH=$$arch GOARM=7 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/$$app-linux-$$target ./cmd/$$app; \
		done; \
	done

build-windows: web-build
	mkdir -p bin
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/openmili-panel.exe ./cmd/openmili-panel
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/openmili-partner-hub.exe ./cmd/openmili-partner-hub

build-all: build-linux build-windows
