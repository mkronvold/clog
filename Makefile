# Citizen Log build
# Linux GUI needs CGO + webkit2gtk-4.1. CLI-only builds use -tags nogui and CGO_ENABLED=0.

VERSION ?= 0.1.0
VERSION_FLAG = -X github.com/mkronvold/clog/internal/version.Version=$(VERSION)
LDFLAGS_GUI_WIN = -H windowsgui -s -w $(VERSION_FLAG)
LDFLAGS = -s -w $(VERSION_FLAG)

.PHONY: all test cli gui linux-gui linux-cli windows icons clean

all: test linux-gui windows linux-cli

icons:
	python3 build/generate_icons.py
	go run github.com/akavel/rsrc@v0.10.2 -ico build/windows/icon.ico -o cmd/clog/rsrc_windows_amd64.syso

test:
	go test ./...

cli:
	CGO_ENABLED=0 go build -tags nogui -ldflags "$(LDFLAGS)" -o clog ./cmd/clog

gui: linux-gui

linux-gui:
	CGO_ENABLED=1 go build -tags desktop,production,webkit2_41 -ldflags "$(LDFLAGS)" -o dist/clog-linux-amd64 ./cmd/clog

linux-cli:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags nogui -ldflags "$(LDFLAGS)" -o dist/clog-cli-linux-amd64 ./cmd/clog

windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags desktop,production -ldflags "$(LDFLAGS_GUI_WIN)" -o dist/clog-windows-amd64.exe ./cmd/clog

clean:
	rm -rf dist clog clog.exe
