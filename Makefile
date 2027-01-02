# Roster – Build- und Entwicklungs-Tasks.
# modernc-SQLite + gopsutil sind CGo-frei, daher CGO_ENABLED=0 für statische Cross-Builds.

# Versionsnummer aus der VERSION-Datei (Single Source of Truth); überschreibbar via `make VERSION=x`.
VERSION ?= $(shell cat $(CURDIR)/VERSION 2>/dev/null || echo 0.0.0-dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
GOFLAGS := CGO_ENABLED=0
BIN := bin
AGENT_EMBED := internal/server/agentdist/bin
# Windows-EXEs nach dem Linken: Mindest-Windows-Version im PE-Kopf von 10.0 auf 6.1 senken,
# damit sie auch auf Windows 7/8 und Server 2008 R2–2012 R2 starten (siehe tools/pepatch).
PEPATCH := go run ./tools/pepatch

.PHONY: help web server agent agents-embed agent-signing-key clients-embed viewer tray install-tray install-tray-autostart uninstall-tray build test vet tidy clean run-server cross demo-sim

help: ## Diese Hilfe anzeigen
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n",$$1,$$2}'

web: ## Frontend bauen (nach web/dist, wird ins Server-Binary eingebettet)
	cd web && npm install && npm run build

# Signaturschlüssel für Agent-Updates (cmd/agentsign). Liegt er vor (Datei oder
# ROSTER_AGENT_SIGNING_KEY), bekommen die Agents den öffentlichen Schlüssel eingebaut und
# jedes Binary eine .sig – diese Agents nehmen danach nur noch signierte Updates an.
# Ohne Schlüssel (z. B. Selbstbau/Docker): unsignierte Agents wie bisher.
SIGN_KEY ?= $(HOME)/.config/roster/agent-signing.key
AGENT_PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 freebsd/amd64

agents-embed: ## Agent-Binaries für alle Plattformen ins Server-Embed cross-kompilieren (signiert, falls Schlüssel vorhanden)
	@set -e; mkdir -p $(AGENT_EMBED); rm -f $(AGENT_EMBED)/*.sig; \
	KEYARG=""; if [ -f "$(SIGN_KEY)" ]; then KEYARG="-key $(SIGN_KEY)"; fi; \
	SIGNER=""; PUB=""; \
	if [ -n "$$KEYARG" ] || [ -n "$$ROSTER_AGENT_SIGNING_KEY" ]; then \
		SIGNER=$$(mktemp); go build -o $$SIGNER ./cmd/agentsign; PUB=$$($$SIGNER $$KEYARG -pub); \
		echo "Agents werden signiert (Schlüssel $$PUB)"; \
	else echo "WARNUNG: kein Signaturschlüssel ($(SIGN_KEY)) – Agents werden unsigniert gebaut"; fi; \
	LD="$(LDFLAGS)"; if [ -n "$$PUB" ]; then LD="$$LD -X github.com/boonkerz/roster/internal/agent/update.PublicKey=$$PUB"; fi; \
	for pf in $(AGENT_PLATFORMS); do \
		os=$${pf%/*}; arch=$${pf#*/}; out=$(AGENT_EMBED)/agent-$$os-$$arch; [ $$os = windows ] && out=$$out.exe; \
		echo "  $$os/$$arch"; $(GOFLAGS) GOOS=$$os GOARCH=$$arch go build -ldflags "$$LD" -o $$out ./cmd/agent; \
		if [ $$os = windows ]; then $(PEPATCH) $$out; fi; \
		if [ -n "$$SIGNER" ]; then $$SIGNER $$KEYARG -version $(VERSION) -platform $$os-$$arch $$out; fi; \
	done; \
	if [ -n "$$SIGNER" ]; then rm -f $$SIGNER; fi

agent-signing-key: ## Neuen Signaturschlüssel für Agent-Updates erzeugen (nach $(SIGN_KEY))
	@mkdir -p $(dir $(SIGN_KEY)); go run ./cmd/agentsign -genkey $(SIGN_KEY)

# Viewer und Taskleisten-App in derselben Version wie der Server einbetten – sonst liefert
# „Einstellungen → Downloads“ veraltete Clients aus (macOS nur über den Release-Workflow).
clients-embed: viewer-embed viewer-embed-arm64 viewer-embed-windows tray-embed tray-embed-arm64 tray-embed-windows ## Viewer + Tray (Linux/Windows) ins Server-Embed

server: web agents-embed clients-embed ## Server-Binary bauen (inkl. Frontend, Agent-, Viewer- und Tray-Downloads)
	$(GOFLAGS) go build -ldflags "$(LDFLAGS)" -o $(BIN)/server ./cmd/server

demo-sim: ## Geräte-Simulator für die öffentliche Demo (deploy/demo)
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(BIN)/demo-sim ./cmd/demo-sim

agent: ## Agent-Binary für die aktuelle Plattform bauen
	$(GOFLAGS) go build -ldflags "$(LDFLAGS)" -o $(BIN)/agent ./cmd/agent

viewer: ## Nativer Fernsteuerungs-Viewer für die aktuelle Plattform (SDL3, cgo-frei)
	$(GOFLAGS) go build -ldflags "$(LDFLAGS)" -o $(BIN)/roster-viewer ./cmd/viewer

tray: ## Taskleisten-App für die aktuelle Plattform bauen (SDL3, cgo-frei)
	$(GOFLAGS) go build -ldflags "$(LDFLAGS)" -o $(BIN)/roster-tray ./cmd/tray

tray-cross: ## Taskleisten-App für Linux/Windows/macOS bauen (SDL3 wird zur Laufzeit geladen)
	$(GOFLAGS) GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/roster-tray-linux-amd64      ./cmd/tray
	$(GOFLAGS) GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/roster-tray-windows-amd64.exe ./cmd/tray
	$(PEPATCH) $(BIN)/roster-tray-windows-amd64.exe
	$(GOFLAGS) GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/roster-tray-darwin-arm64     ./cmd/tray

# Benutzer-Installation der Taskleisten-App (kein root nötig) – dünne Hülle um
# `roster-tray --install`, das auch ohne Quellbaum funktioniert (Download aus den
# Einstellungen). PREFIX überschreibbar, z. B. `sudo make install-tray PREFIX=/usr/local`.
PREFIX ?= $(HOME)/.local

install-tray: tray ## roster-tray + Desktop-Eintrag/Symbol installieren (Anwendungsmenü)
	$(BIN)/roster-tray --install --prefix "$(PREFIX)"

install-tray-autostart: tray ## Zusätzlich beim Anmelden ins Tray starten
	$(BIN)/roster-tray --install --autostart --prefix "$(PREFIX)"

uninstall-tray: ## Taskleisten-App und Desktop-Eintrag wieder entfernen
	$(BIN)/roster-tray --uninstall --prefix "$(PREFIX)"

viewer-embed: ## Linux-Viewer ins Server-Embed bauen (cgo-frei; SDL3 aus dem System)
	mkdir -p internal/server/viewerdist/bin
	$(GOFLAGS) GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o internal/server/viewerdist/bin/roster-viewer-linux-amd64 ./cmd/viewer
	echo "$(VERSION)" > internal/server/viewerdist/bin/roster-viewer-linux-amd64.version

viewer-embed-arm64: ## Linux-ARM64-Viewer ins Server-Embed bauen (Raspberry Pi & Co.)
	mkdir -p internal/server/viewerdist/bin
	$(GOFLAGS) GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o internal/server/viewerdist/bin/roster-viewer-linux-arm64 ./cmd/viewer
	echo "$(VERSION)" > internal/server/viewerdist/bin/roster-viewer-linux-arm64.version

# SDL3-Laufzeitbibliotheken zum Bündeln für Windows/macOS (der Viewer selbst ist
# cgo-frei; SDL3 wird zur Laufzeit geladen). Pfade überschreibbar via `make VAR=…`.
SDL3_WIN_DLL   ?= third_party/sdl3/SDL3.dll
SDL3_MAC_DYLIB ?= third_party/sdl3/libSDL3.dylib
SDL3_VERSION   ?= 3.4.12

fetch-sdl3: ## SDL3-Windows-DLL (zum Bündeln) herunterladen und entpacken
	mkdir -p third_party/sdl3
	curl -fsSL -o /tmp/sdl3-win.zip "https://github.com/libsdl-org/SDL/releases/download/release-$(SDL3_VERSION)/SDL3-$(SDL3_VERSION)-win32-x64.zip"
	unzip -o -j /tmp/sdl3-win.zip SDL3.dll -d third_party/sdl3
	rm -f /tmp/sdl3-win.zip

viewer-embed-windows: ## Windows-Viewer (cgo-frei) + gebündelte SDL3.dll als ZIP ins Embed
	mkdir -p internal/server/viewerdist/bin
	rm -rf $(BIN)/stage-viewer-win && mkdir -p $(BIN)/stage-viewer-win
	$(GOFLAGS) GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/stage-viewer-win/roster-viewer.exe ./cmd/viewer
	$(PEPATCH) $(BIN)/stage-viewer-win/roster-viewer.exe
	cp "$(SDL3_WIN_DLL)" $(BIN)/stage-viewer-win/SDL3.dll
	cd $(BIN)/stage-viewer-win && zip -j roster-viewer-windows-amd64.zip roster-viewer.exe SDL3.dll
	mv $(BIN)/stage-viewer-win/roster-viewer-windows-amd64.zip internal/server/viewerdist/bin/roster-viewer-windows-amd64.zip
	echo "$(VERSION)" > internal/server/viewerdist/bin/roster-viewer-windows-amd64.zip.version
	rm -rf $(BIN)/stage-viewer-win

viewer-embed-darwin: ## macOS-Viewer (cgo-frei) + gebündelte libSDL3.dylib als ZIP ins Embed
	mkdir -p internal/server/viewerdist/bin
	$(GOFLAGS) GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/roster-viewer ./cmd/viewer
	cp "$(SDL3_MAC_DYLIB)" $(BIN)/libSDL3.dylib
	cd $(BIN) && rm -f roster-viewer-darwin-arm64.zip && zip -j roster-viewer-darwin-arm64.zip roster-viewer libSDL3.dylib
	mv $(BIN)/roster-viewer-darwin-arm64.zip internal/server/viewerdist/bin/roster-viewer-darwin-arm64.zip
	echo "$(VERSION)" > internal/server/viewerdist/bin/roster-viewer-darwin-arm64.zip.version
	rm -f $(BIN)/roster-viewer $(BIN)/libSDL3.dylib

# Taskleisten-App (roster-tray) ins Server-Embed – gleiches Schema wie der Viewer,
# Download in den Einstellungen unter „Downloads“.
tray-embed: ## Linux-Taskleisten-App ins Server-Embed bauen (cgo-frei; SDL3 aus dem System)
	mkdir -p internal/server/traydist/bin
	$(GOFLAGS) GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o internal/server/traydist/bin/roster-tray-linux-amd64 ./cmd/tray
	echo "$(VERSION)" > internal/server/traydist/bin/roster-tray-linux-amd64.version

tray-embed-arm64: ## Linux-ARM64-Taskleisten-App ins Server-Embed bauen (Raspberry Pi & Co.)
	mkdir -p internal/server/traydist/bin
	$(GOFLAGS) GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o internal/server/traydist/bin/roster-tray-linux-arm64 ./cmd/tray
	echo "$(VERSION)" > internal/server/traydist/bin/roster-tray-linux-arm64.version


tray-embed-windows: ## Windows-Taskleisten-App (cgo-frei) + gebündelte SDL3.dll als ZIP ins Embed
	mkdir -p internal/server/traydist/bin
	rm -rf $(BIN)/stage-tray-win && mkdir -p $(BIN)/stage-tray-win
	$(GOFLAGS) GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/stage-tray-win/roster-tray.exe ./cmd/tray
	$(PEPATCH) $(BIN)/stage-tray-win/roster-tray.exe
	cp "$(SDL3_WIN_DLL)" $(BIN)/stage-tray-win/SDL3.dll
	cd $(BIN)/stage-tray-win && zip -j roster-tray-windows-amd64.zip roster-tray.exe SDL3.dll
	mv $(BIN)/stage-tray-win/roster-tray-windows-amd64.zip internal/server/traydist/bin/roster-tray-windows-amd64.zip
	echo "$(VERSION)" > internal/server/traydist/bin/roster-tray-windows-amd64.zip.version
	rm -rf $(BIN)/stage-tray-win

tray-embed-darwin: ## macOS-Taskleisten-App (cgo-frei) + gebündelte libSDL3.dylib als ZIP ins Embed
	mkdir -p internal/server/traydist/bin
	$(GOFLAGS) GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/roster-tray ./cmd/tray
	cp "$(SDL3_MAC_DYLIB)" $(BIN)/libSDL3.dylib
	cd $(BIN) && rm -f roster-tray-darwin-arm64.zip && zip -j roster-tray-darwin-arm64.zip roster-tray libSDL3.dylib
	mv $(BIN)/roster-tray-darwin-arm64.zip internal/server/traydist/bin/roster-tray-darwin-arm64.zip
	echo "$(VERSION)" > internal/server/traydist/bin/roster-tray-darwin-arm64.zip.version
	rm -f $(BIN)/roster-tray $(BIN)/libSDL3.dylib

build: server agent ## Server und Agent bauen

test: ## Tests ausführen
	go test ./...

vet: ## go vet
	go vet ./...

tidy: ## go mod tidy
	go mod tidy

geoip: ## Eingebettete IP→Land-Datenbank erneuern (GEOIP_DIR = Ordner mit *-ipv4-num.csv/*-ipv6-num.csv von ip-location-db)
	go run internal/server/geoip/gen/main.go -in $(GEOIP_DIR) -out internal/server/geoip/data

release: ## Version freigeben: Changelog-Abschnitt, VERSION, Commit + Tag (make release VERSION=0.17.0)
	./scripts/release.sh $(VERSION)

run-server: ## Server lokal starten (SQLite, ohne TLS – nur Entwicklung)
	ROSTER_DB=sqlite://./inventory.db ROSTER_ADDR=:8443 ROSTER_SECURE_COOKIE=false go run ./cmd/server run

# Cross-Compile des Agents für alle Zielplattformen.
cross: web ## Agent für Windows/Linux/macOS und Server für Linux/Windows bauen
	$(GOFLAGS) GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/agent-windows-amd64.exe ./cmd/agent
	$(PEPATCH) $(BIN)/agent-windows-amd64.exe
	$(GOFLAGS) GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/agent-linux-amd64       ./cmd/agent
	$(GOFLAGS) GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/agent-darwin-arm64      ./cmd/agent
	$(GOFLAGS) GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/server-linux-amd64      ./cmd/server
	$(GOFLAGS) GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN)/server-windows-amd64.exe ./cmd/server
	$(PEPATCH) $(BIN)/server-windows-amd64.exe

clean: ## Build-Artefakte entfernen
	rm -rf $(BIN) web/dist/assets
	rm -f $(AGENT_EMBED)/agent-*
