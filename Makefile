# SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Palaver — build entry point. `make help` lists the targets and variables.
# Server: Go app server (server/). Client: Electron app (client/).
# Android: the same UI in a WebView app (android/), *-android targets.
#
# Rules for the comments `make help` reads (checked by `make lint`):
#   ##@ Section        a heading, in file order
#   ## target: text    one line of at most 100 characters, right above the target;
#                      targets without it are internal and not listed
#   ## NAME: text      right above every variable set from outside, which uses ?=

## GO: the Go toolchain
GO      ?= go
## NPM: npm for the client
NPM     ?= npm
## PREFIX: Linux install prefix (install)
PREFIX  ?= $(HOME)/.local
BUILD   := build
OS_NAME := $(shell uname -s)
## MAC_APPS: where install puts Palaver.app on macOS
MAC_APPS ?= $(HOME)/Applications
## MAC_NOTARY_PROFILE: notarytool keychain profile dist-mac submits with
MAC_NOTARY_PROFILE ?= palaver
# Only release tags: the build-* tags of the build-server workflow do not name a version.
VERSION := $(shell git describe --tags --match 'v*' --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)
# The clients' version (client/package.json); electron-builder names the packages after it.
APP_VERSION := $(shell node -p "require('./client/package.json').version" 2>/dev/null)

# Local development database (PostgreSQL 17, peer auth over the socket).
## DEV_DB_PORT: PostgreSQL port of the development database
DEV_DB_PORT ?= 5433
## DEV_DB_NAME: development database (dev-db, run)
DEV_DB_NAME ?= palaver
DEV_DB_URL  := postgres:///$(DEV_DB_NAME)?host=/var/run/postgresql&port=$(DEV_DB_PORT)
# Port 8080 is often taken.
## DEV_LISTEN: address of the development server (run)
DEV_LISTEN  ?= 127.0.0.1:18080

# `livekit-server --dev` uses these fixed development credentials.
DEV_LIVEKIT_ENV := PALAVER_LIVEKIT_URL=ws://127.0.0.1:7880 PALAVER_LIVEKIT_API_KEY=devkey PALAVER_LIVEKIT_API_SECRET=secret

# The device to install on: ANDROID_SERIAL picks one when several are
# connected, as adb and Gradle do.
# Each platform's own default location, as Android Studio installs it.
## ANDROID_HOME: Android SDK
ANDROID_HOME ?= $(if $(filter Darwin,$(OS_NAME)),$(HOME)/Library/Android/sdk,$(HOME)/Android/Sdk)
## ADB: adb from the SDK
ADB          ?= $(ANDROID_HOME)/platform-tools/adb
GRADLE       := cd android && ANDROID_HOME=$(ANDROID_HOME) ./gradlew
ANDROID_APP  := de.iguild.palaver
ANDROID_APK  := android/app/build/outputs/apk
ANDROID_RELEASE_APK := $(ANDROID_APK)/release/$(ANDROID_APP)-$(APP_VERSION)-release.apk
ANDROID_DEBUG_APK   := $(ANDROID_APK)/debug/$(ANDROID_APP)-$(APP_VERSION)-debug.apk
GRADLE_PROPS := $(or $(GRADLE_USER_HOME),$(HOME)/.gradle)/gradle.properties
## OUT: where apk-android puts the APK
OUT          ?= $(or $(OUT_DEFAULT),out)
# GE-Proton's wine, the newest in Steam's compatibilitytools.d, else
# WINE_FALLBACK (a wine binary, if set), else the system's wine. Its own wine
# prefix under build/ keeps ~/.wine untouched.
## WINE_BIN: directory with the wine that build-windows uses
WINE_BIN     ?= $(patsubst %/wine,%,$(or $(lastword $(sort $(wildcard \
                  $(HOME)/.steam/root/compatibilitytools.d/GE-Proton*/files/bin/wine \
                  $(HOME)/.steam/steam/compatibilitytools.d/GE-Proton*/files/bin/wine \
                  $(HOME)/.local/share/Steam/compatibilitytools.d/GE-Proton*/files/bin/wine))), \
                  $(WINE_FALLBACK)))

# The targets every Makefile of ours documents; make lint checks it.
REQUIRED_TARGETS := clean distclean debug install uninstall deploy lint
# Maintainer targets, where present.
INTERNAL_MK := $(wildcard internal.mk)
# The files make help reads; the documented variables, handed to make-help.awk with make's values.
HELP_FILES = $(firstword $(MAKEFILE_LIST)) $(INTERNAL_MK)
HELP_VARS = $(shell sed -n 's/^## \([A-Z][A-Z0-9_]*\): .*/\1/p' $(HELP_FILES))

.PHONY: all help debug install uninstall deploy clean distclean lint test web \
        run dev-db livekit-dev client-deps client-run server-debug server-release client-debug client-release \
        web-android debug-android release-android apk-android check-signing install-android uninstall-android test-android audit-deps lock-android build-windows tray-icons linux-icons \
        appx-assets linux-packages

all: debug

##@ Build

## debug: debug builds of server and client (build/debug/, client/release/)
debug: server-debug client-debug

server-debug:
	cd server && $(GO) build -ldflags '$(LDFLAGS)' -o ../$(BUILD)/debug/palaverd ./cmd/palaverd

client-debug: client-deps
	cd client && $(NPM) run dist:dir

server-release:
	cd server && CGO_ENABLED=0 $(GO) build -trimpath -ldflags '-s -w $(LDFLAGS)' -o ../$(BUILD)/release/palaverd ./cmd/palaverd

# The client only: the server is installed by hand (INSTALL.md).
ifeq ($(OS_NAME),Darwin)

LSREGISTER := /System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister

# macOS: client only (the server runs on Linux). The app is ad-hoc signed,
# so it runs on the Mac that built it without an Apple Developer ID.
client-release: client-deps
	cd client && $(NPM) run dist:mac

## install: release build of the client; Linux: AppImage to PREFIX, macOS: Palaver.app to MAC_APPS
install: client-release
	mkdir -p $(MAC_APPS)
	rm -rf $(MAC_APPS)/Palaver.app
	cp -R "$$(ls -d client/release/mac*/Palaver.app | head -1)" $(MAC_APPS)/
# Copying a bundle does not register it: Launch Services keeps pointing at the
# build output, so the installed app stays out of Spotlight and the Apps view
# while `make clean` leaves a dangling entry behind. Drop the build copy —
# macOS re-registers it on sight, which would list Palaver twice — and
# register the installed one. The DMG in client/release/ stays.
# The unregister is what actually removes the build copy's entry: deleting the
# bundle alone leaves it in the database, pointing at a path that is gone. It
# fails harmlessly when there is nothing registered yet, hence the || true.
	@$(LSREGISTER) -u "$$(ls -d client/release/mac*/Palaver.app | head -1)" 2>/dev/null || true
	rm -rf "$$(ls -d client/release/mac*/Palaver.app | head -1)"
	$(LSREGISTER) -f $(MAC_APPS)/Palaver.app
# The Apps view lists what Spotlight has indexed, and a freshly built bundle
# takes a while to get there — around 105 seconds when measured on this app,
# during which the app looks like it was never installed. Wait it out so the
# target only returns once the app can be found.
	@printf 'Waiting for Spotlight to index the app'
	@for i in $$(seq 1 60); do \
		if mdls -name kMDItemContentType $(MAC_APPS)/Palaver.app 2>/dev/null | grep -q application-bundle; then \
			printf ' done\n'; exit 0; \
		fi; \
		printf '.'; sleep 5; \
	done; printf '\nnot indexed yet — it should show up in Apps shortly\n'

## uninstall: remove what install put in place
uninstall:
	-$(LSREGISTER) -u $(MAC_APPS)/Palaver.app
	rm -rf $(MAC_APPS)/Palaver.app

# A DMG for other Macs: signed with the Developer ID certificate, notarized and
# stapled, so Gatekeeper clears it offline. Needs the notarytool profile
# (`xcrun notarytool store-credentials`, README); a signed but unnotarized DMG
# is what Gatekeeper refuses on every Mac but this one.
## dist-mac: signed and notarized DMG in client/release, for other Macs
dist-mac: client-deps
	cd client && $(NPM) run dist:mac
	dmg="$$(ls -t client/release/Palaver-$(APP_VERSION)*.dmg | head -1)"; \
	xcrun notarytool submit "$$dmg" --keychain-profile $(MAC_NOTARY_PROFILE) --wait && \
	xcrun stapler staple "$$dmg" && \
	xcrun stapler validate "$$dmg" && \
	echo "notarized: $$dmg"

else

# Older AppImages go first: install takes the one of this version by name.
client-release: client-deps
	rm -f client/release/*.AppImage
	cd client && $(NPM) run dist:linux

## install: release build of the client; Linux: AppImage to PREFIX, macOS: Palaver.app to MAC_APPS
install: client-release
	install -Dm755 client/release/Palaver-$(APP_VERSION).AppImage $(PREFIX)/bin/palaver
# The launcher runs the AppImage by its full path: ~/.local/bin is only on
# the session's PATH if it existed at login, which a first install cannot
# promise. StartupWMClass matches the window class Electron sets ("palaver").
	install -d $(PREFIX)/share/applications
	sed 's|^Exec=palaver |Exec=$(PREFIX)/bin/palaver |' client/palaver.desktop > $(PREFIX)/share/applications/palaver.desktop
	install -Dm644 client/resources/icon.png $(PREFIX)/share/icons/hicolor/512x512/apps/palaver.png
	-gtk-update-icon-cache -q -t $(PREFIX)/share/icons/hicolor
	-update-desktop-database -q $(PREFIX)/share/applications
# AppImages need libfuse 2, which Arch and CachyOS do not install by default.
	@ldconfig -p 2>/dev/null | grep -q 'libfuse\.so\.2' || \
		echo "note: the AppImage needs libfuse 2 (Arch/CachyOS: sudo pacman -S fuse2)"

# palaverd: earlier installs put it there as well.
## uninstall: remove what install put in place
uninstall:
	rm -f $(PREFIX)/bin/palaverd $(PREFIX)/bin/palaver $(PREFIX)/share/applications/palaver.desktop \
	      $(PREFIX)/share/icons/hicolor/512x512/apps/palaver.png

endif

# Public project: no server install or update from here.
## deploy: print where the server install and update guides are (nothing is deployed)
deploy:
	@echo "Palaver servers are installed and updated by hand:"
	@echo "  INSTALL.md, UPDATE.md (apt), INSTALL-TARBALL.md, UPDATE-TARBALL.md (tarball)"

## web: web client in client/dist/web/ (released as palaver-web-<version>.tar.gz)
web: client-deps
	cd client && $(NPM) run build:web

## linux-packages: AppImage and .deb in client/release/ (install builds the AppImage only)
linux-packages: client-deps
	rm -f client/release/*.AppImage client/release/*.deb
	cd client && $(NPM) run dist:linux-packages

## build-windows: Windows installer (NSIS) in client/release/, built on Linux with wine (WINE_BIN)
build-windows: client-deps
	@test -n "$(WINE_BIN)" -o -n "$$(command -v wine)" || \
		{ echo "no wine: install GE-Proton (Steam compatibilitytools.d) or wine, or set WINE_BIN"; exit 1; }
	mkdir -p $(BUILD)/wine
	rm -f client/release/*.exe
	cd client && PATH="$(if $(WINE_BIN),$(WINE_BIN):)$$PATH" WINEPREFIX="$(abspath $(BUILD))/wine" \
		WINEDEBUG=-all WINEDLLOVERRIDES="mscoree,mshtml=" $(NPM) run dist:win

##@ Android

## web-android: the UI and the bridge script in client/dist/android/ (the app's assets)
web-android: client-deps
	cd client && $(NPM) run build:android

## debug-android: debug build of the Android app, installed on the connected device
debug-android: web-android
	$(GRADLE) assembleDebug
	$(ADB) install -r $(ANDROID_DEBUG_APK)

## release-android: signed release APK (palaver* properties in ~/.gradle/gradle.properties)
release-android: check-signing web-android
	$(GRADLE) assembleRelease

## apk-android: signed release APK copied to $(OUT)/apk/de.iguild.palaver-<version>.apk
apk-android: release-android
	mkdir -p $(OUT)/apk
	cp $(ANDROID_RELEASE_APK) $(OUT)/apk/$(ANDROID_APP)-$(APP_VERSION).apk
	@echo "APK: $(OUT)/apk/$(ANDROID_APP)-$(APP_VERSION).apk"

## install-android: signed release build installed on the connected device
install-android: release-android
	$(ADB) install -r $(ANDROID_RELEASE_APK)

# Names only, values are never read out; ORG_GRADLE_PROJECT_* counts as Gradle reads it too.
check-signing:
	@for p in palaverStoreFile palaverStorePassword palaverKeyAlias; do \
		grep -qsE "^[[:space:]]*$$p[[:space:]]*=" $(GRADLE_PROPS) || env | grep -q "^ORG_GRADLE_PROJECT_$$p=" || \
		{ echo "No release key: $$p missing in $(GRADLE_PROPS) (needs palaverStoreFile, palaverStorePassword, palaverKeyAlias)" >&2; exit 1; }; \
	done

## uninstall-android: remove the release and the debug app from the connected device
uninstall-android:
	-$(ADB) uninstall $(ANDROID_APP)
	-$(ADB) uninstall $(ANDROID_APP).debug

##@ Check

# The web build is part of it: vite fails on any warning.
## lint: Makefile comments, server, scripts, client and Android linters, zero tolerance (a blocker)
lint: client-deps web-android web
	awk -v required="$(REQUIRED_TARGETS)" -f scripts/make-lint.awk $(firstword $(MAKEFILE_LIST))
	awk -v required="$(REQUIRED_TARGETS)" -v bat=1 -f scripts/make-lint.awk Makefile.bat
	$(if $(INTERNAL_MK),awk -v required= -f scripts/make-lint.awk $(INTERNAL_MK))
	cd server && golangci-lint run ./...
	shellcheck -x scripts/*.sh $(foreach p,palaver-server palaver-livekit,$(addprefix deploy/$(p)/,postinst prerm postrm))
	scripts/check-guides.sh
	cd client && $(NPM) run lint
	$(GRADLE) lint

## test: the (minimal) unit tests: server, scrypt, Android
test: test-android
	cd server && $(GO) test ./...
	cd client && $(NPM) run check:scrypt
	cd client && $(NPM) run check:curves

## test-android: JVM unit tests of the Android app (scrypt against Node's output)
test-android: web-android
	$(GRADLE) testDebugUnitTest

# osv-scanner: named files, so no ignore rule hides them and a missing one fails.
# gradle.lockfile: the resolved tree (make lock-android); the catalog adds the build plugins.
## audit-deps: known vulnerabilities in the server, client and Android dependencies (needs network)
audit-deps:
	@for tool in go govulncheck osv-scanner; do \
		command -v $$tool >/dev/null || { echo "audit-deps: $$tool is not installed" >&2; exit 1; }; \
	done
	cd server && govulncheck ./...
	cd client && $(NPM) audit --package-lock-only
	osv-scanner scan source --x-plugins java/gradleversioncatalog -L android/app/gradle.lockfile -L android/gradle/libs.versions.toml

## lock-android: refresh android/app/gradle.lockfile after a dependency change
lock-android:
	$(GRADLE) :app:dependencies --write-locks

##@ Development

## run: debug server against the development database and LiveKit
run: server-debug
	PALAVER_DATABASE_URL='$(DEV_DB_URL)' PALAVER_LISTEN=$(DEV_LISTEN) $(DEV_LIVEKIT_ENV) $(BUILD)/debug/palaverd serve

## client-run: build and start the client from source
client-run:
	cd client && $(NPM) start

## livekit-dev: local LiveKit server in development mode
livekit-dev:
	livekit-server --dev --bind 127.0.0.1

## dev-db: create the development database
dev-db:
	createdb -p $(DEV_DB_PORT) $(DEV_DB_NAME)

##@ Assets (the results are committed)

## tray-icons: client/resources/tray/ from the design system's Tray assets (rsvg-convert)
tray-icons:
	cd client && node scripts/build-tray-icons.js

## linux-icons: the Linux icon set in client/resources/linux/ (rsvg-convert)
linux-icons:
	client/scripts/build-linux-icons.sh

## appx-assets: the Store package's tiles in client/resources/appx/ (rsvg-convert, ImageMagick)
appx-assets:
	client/scripts/build-appx-assets.sh

# Install scripts run for these packages only (native modules, esbuild's binary, 7-Zip for the Windows build).
# Same list in client/package.json "allowScripts" (npm 11) and in Makefile.bat :deps.
NPM_SCRIPTS := esbuild uiohook-napi @vencord/venmic electron-winstaller

client-deps:
	cd client && $(NPM) ci --no-audit --no-fund --ignore-scripts
	cd client && $(NPM) rebuild $(NPM_SCRIPTS)

##@ Housekeeping

## help: list the targets and variables
help:
	@$(foreach v,$(HELP_VARS),$(v)='$($(v))') awk -f scripts/make-help.awk $(HELP_FILES)
	@echo
	@echo "More in README.md and docs/."

## clean: remove build output
clean:
	rm -rf $(BUILD) client/dist client/release android/build android/app/build

## distclean: clean plus the downloaded dependencies
distclean: clean
	rm -rf client/node_modules android/.gradle android/.kotlin

-include $(INTERNAL_MK)
