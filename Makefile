# pufflauncher — run `make help` for targets.

BIN      := bin/pufflauncher
DIST     := dist
SSPKG    := github.com/lucasmb/pufflauncher/internal/scrape
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
ldval     = $(shell go run ./tools/ldval '$(1)')
LDFLAGS   = -s -w -X main.version=$(VERSION) $(if $(SS_DEVID),-X $(SSPKG).devID=$(call ldval,$(SS_DEVID)) -X $(SSPKG).devPassword=$(call ldval,$(SS_DEVPASSWORD)))
# App secrets (SS_DEVID, SS_DEVPASSWORD) come from .env if it exists; see .env.example.
-include .env
# ScreenScraper developer ID for this app (ask once on the screenscraper.fr forum):
# make build SS_DEVID=... SS_DEVPASSWORD=...   Users then only need their own login.
SS_DEVID       ?=
SS_DEVPASSWORD ?=
GOFLAGS  := -trimpath
PKG      := ./cmd/pufflauncher

# pack options: make pack SRC="path/to/game-folder other.zip" [COMP=xz] [OUT=dir]
SRC  ?=
COMP ?= zstd
OUT  ?=

# Windows .exe icon: the app's own, or make cross ICON=path/to/icon.png (256x256 PNG works best).
# The window icon at runtime is the same picture (built in), unless config.toml's `icon` names another.
ICON ?= internal/ui/icon.png
WINRES := github.com/tc-hib/go-winres@v0.3.3

.PHONY: help build run dev profile test race vet fmt fmt-check check cross appimage notices clean pack scrape bump next-version

help: ## list targets
	@grep -hE '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

build: ## build bin/pufflauncher
	go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(BIN) $(PKG)

run: ## open the frontend
	go run -ldflags '$(LDFLAGS)' $(PKG)

DEV_ADDR ?= localhost:6060
dev: ## open the frontend for development: debug log on stderr, frame/CPU/memory overlay, pprof
	go run -ldflags '$(LDFLAGS)' $(PKG) -dev $(DEV_ADDR)

profile: ## while `make dev` runs: record 20 s of CPU use and open it in the browser
	go tool pprof -http=localhost:0 'http://$(DEV_ADDR)/debug/pprof/profile?seconds=20'

test: ## run all tests
	go test ./...

race: ## run all tests with the race detector
	go test -race ./...

vet: ## go vet
	go vet ./...

fmt: ## format the code
	gofmt -w .

fmt-check: ## fail if code is not formatted
	@test -z "$$(gofmt -l .)" || { echo "needs gofmt:"; gofmt -l .; exit 1; }

check: fmt-check vet test ## everything CI should run

# Windows and macOS build without cgo; Linux needs cgo for the window/GL libs,
# so it is built natively here rather than cross-compiled.
cross: ## build release binaries into dist/ [ICON=icon.png for the .exe icon]
	mkdir -p $(DIST)
	go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(DIST)/pufflauncher-linux-amd64 $(PKG)
	$(if $(ICON),go run $(WINRES) simply --icon "$(ICON)" --out $(PKG)/rsrc)
	GOOS=windows GOARCH=amd64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(DIST)/pufflauncher-windows-amd64.exe $(PKG)
	rm -f $(PKG)/rsrc_windows_*.syso
	GOOS=darwin  GOARCH=arm64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(DIST)/pufflauncher-macos-arm64 $(PKG)
	GOOS=darwin  GOARCH=amd64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(DIST)/pufflauncher-macos-amd64 $(PKG)

# A Linux binary has no icon of its own, and docks and menus take theirs from a desktop entry
# (matched by the window's X11 class, its title): the AppImage carries the icon and that entry. appimagetool comes from PATH, else is downloaded into bin/ once.
# Build files stay in bin/, so dist/ holds only what a release uploads.
APPDIR       := bin/AppDir
APPIMAGE     := $(DIST)/pufflauncher-linux-x86_64.AppImage
APPIMAGETOOL ?= $(or $(shell command -v appimagetool 2>/dev/null),bin/appimagetool)
APPICONS     := assets/AppIcons/Assets.xcassets/AppIcon.appiconset

appimage: ## build dist/pufflauncher-linux-x86_64.AppImage, with the app icons (assets/AppIcons) and a menu entry
	rm -rf $(APPDIR) && mkdir -p $(APPDIR)/usr/bin $(DIST)
	go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(APPDIR)/usr/bin/pufflauncher $(PKG)
	cp LICENSE THIRD_PARTY_NOTICES.txt $(APPDIR)/
	for s in 16 32 64 128 256 512; do \
	  mkdir -p $(APPDIR)/usr/share/icons/hicolor/$${s}x$${s}/apps && \
	  cp $(APPICONS)/$$s.png $(APPDIR)/usr/share/icons/hicolor/$${s}x$${s}/apps/pufflauncher.png || exit 1; \
	done
	cp $(APPICONS)/256.png $(APPDIR)/pufflauncher.png
	ln -s pufflauncher.png $(APPDIR)/.DirIcon
	ln -s usr/bin/pufflauncher $(APPDIR)/AppRun
	printf '[Desktop Entry]\nType=Application\nName=pufflauncher\nComment=Shelves of your ScummVM, DOS and console games\nExec=pufflauncher\nIcon=pufflauncher\nCategories=Game;\nTerminal=false\nStartupWMClass=pufflauncher\n' > $(APPDIR)/pufflauncher.desktop
	test -x $(APPIMAGETOOL) || { mkdir -p bin && curl -fL -o $(APPIMAGETOOL) https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage && chmod +x $(APPIMAGETOOL); }
	ARCH=x86_64 APPIMAGE_EXTRACT_AND_RUN=1 $(APPIMAGETOOL) --no-appstream $(APPDIR) $(APPIMAGE)
	@ls -lh $(APPIMAGE)

notices: ## regenerate THIRD_PARTY_NOTICES.txt: the license of every module built into the desktop binaries
	{ echo "pufflauncher is GPL-3.0-or-later (see LICENSE). It is built with these modules, under their own licenses."; \
	  echo "Bundled fonts carry their SIL Open Font License beside them (internal/ui/promptfont, internal/theme/builtin/pufftheme/fonts);"; \
	  echo "the ES-DE system list and the system pictures' credits are at the end of this file."; \
	  for os in linux darwin windows; do GOOS=$$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' $(PKG); done | sort -u | \
	  while read -r mod ver dir; do \
	    printf '\n\n==== %s %s ====\n\n' "$$mod" "$$ver"; \
	    cat $$(ls "$$dir" | grep -i -E '^(licen[cs]e|copying|unlicense|notice)' | sed "s|^|$$dir/|"); \
	  done; \
	  printf '\n\n==== ES-DE system list ====\n\n'; cat internal/library/ES-DE_LICENSE.txt; \
	  printf '\n\n==== System pictures ====\n\n'; cat internal/theme/systems/CREDITS.md; } > THIRD_PARTY_NOTICES.txt

pack: ## convert games to .sqsh: make pack SRC="folder/ game.zip" [COMP=xz] [OUT=dir]
	@test -n "$(SRC)" || { echo 'usage: make pack SRC="path/to/folder path/to/game.zip" [COMP=zstd|xz|gzip] [OUT=dir]'; exit 2; }
	go run $(PKG) pack -comp $(COMP) $(if $(OUT),-o "$(OUT)") $(SRC)

scrape: ## download missing box art
	go run -ldflags '$(LDFLAGS)' $(PKG) scrape

clean: ## remove build output
	rm -rf bin $(DIST)

# Release tags: CI runs this on every merge into main. Locally it tags HEAD and pushes the tag, which starts a
# release of that commit. A tag that is only local is what made local and GitHub versions disagree, so it always pushes.
PART ?= auto
bump: ## tag HEAD with the next vX.Y.Z and push it (= release it) [PART=major|minor|patch]
	git fetch --tags origin
	go run ./tools/bump -part $(PART) -push

next-version: ## print the version the next release would get
	@git fetch -q --tags origin; go run ./tools/bump -part $(PART) -dry
