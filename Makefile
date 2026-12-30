# sclog build
# Linux GUI needs CGO + webkit2gtk-4.1. CLI-only builds use -tags nogui and CGO_ENABLED=0.

VERSION ?= 0.1.0
LDFLAGS_GUI_WIN = -H windowsgui -s -w
LDFLAGS = -s -w

.PHONY: all test cli gui linux-gui linux-cli windows clean

all: test linux-gui windows linux-cli

test:
	go test ./...

cli:
	CGO_ENABLED=0 go build -tags nogui -o sclog ./cmd/sclog

gui: linux-gui

linux-gui:
	CGO_ENABLED=1 go build -tags desktop,production,webkit2_41 -o dist/sclog-linux-amd64 ./cmd/sclog

linux-cli:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags nogui -ldflags "$(LDFLAGS)" -o dist/sclog-cli-linux-amd64 ./cmd/sclog

windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags desktop,production -ldflags "$(LDFLAGS_GUI_WIN)" -o dist/sclog-windows-amd64.exe ./cmd/sclog

clean:
	rm -rf dist sclog sclog.exe
