SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

JAVA_HOME_DEFAULT := $(HOME)/.local/share/mise/installs/java/temurin-21.0.13.1+2.0.LTS
ifneq ($(wildcard $(JAVA_HOME_DEFAULT)),)
export JAVA_HOME := $(JAVA_HOME_DEFAULT)
endif
export ANDROID_HOME ?= $(HOME)/Library/Android/sdk

SPATIAL_LINT ?= $(firstword $(wildcard ../pico-space-pro-kit/tools/spatial-lint/cli.mjs))
OUT_DIR ?= /tmp/netsight-release
# Aligned with android/app/build.gradle.kts versionName (versionCode 5) and
# android/vibelab.yaml version.name after the 0.3.1/0.3.2 diagnostic increments.
VERSION ?= v0.3.2

.PHONY: help test test-bridge test-web test-android build build-bridge build-web build-android release-artifacts dev lint-spatial audit audit-ip i18n-check asset-audit entry-guard

help:
	@echo "NetSight MR — Available Makefile targets:"
	@echo "  make test              Run Go bridge, WebSpatial, and Android unit/lint suites"
	@echo "  make build             Build netdeck-bridge, web dist, and Android debug/release APKs"
	@echo "  make dev               Boot live netdeck-bridge (:9477) + WebSpatial dev UI (:5173)"
	@echo "  make lint-spatial      Run PICO OS 6 Spatial UI linter across web/ and android/"
	@echo "  make audit             Run zero-leak + IP-word + entry-guard + i18n key audits"
	@echo "  make audit-ip          Run the third-party brand-word lexicon scan only"
	@echo "  make i18n-check        Verify Android/Web panel copy key alignment (T31)"
	@echo "  make asset-audit       Verify store image specs, manifest and R1001 icons (T28)"
	@echo "  make entry-guard        Verify the packaged entry is ComputerPanel (T07 route B)"
	@echo "  make release-artifacts Cross-compile netdeck-bridge + package APKs into $(OUT_DIR)"

test: test-bridge test-web test-android

test-bridge:
	cd bridge && go vet ./... && go test -v -race -count=1 ./...

test-web:
	cd web && npm test && npx tsc --noEmit

test-android:
	cd android && ./gradlew testDebugUnitTest lintDebug --no-daemon

build: build-bridge build-web build-android

build-bridge:
	mkdir -p bridge/bin
	cd bridge && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/netdeck-bridge ./cmd/netdeck-bridge

build-web:
	cd web && npm run build

build-android:
	cd android && ./gradlew :app:assembleDebug :app:assembleRelease --no-daemon
	@ZIPALIGN="$$(find "$(ANDROID_HOME)/build-tools" -name zipalign -type f 2>/dev/null | sort -V | tail -n1)"; \
	if [ -n "$$ZIPALIGN" ]; then \
		"$$ZIPALIGN" -c -P 16 4 android/app/build/outputs/apk/debug/app-debug.apk && \
		"$$ZIPALIGN" -c -P 16 4 android/app/build/outputs/apk/release/app-release-unsigned.apk && \
		echo "16KB zipalign verification passed."; \
	fi
# Local side-load build with the Android debug certificate:
#   cd android && ./gradlew :app:assembleRelease -Pvibelab.localDebugSigning=true
# which produces app/build/outputs/apk/release/app-release.apk.

release-artifacts: build-android
	mkdir -p "$(OUT_DIR)"
	cd bridge && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$(OUT_DIR)/netdeck-bridge-darwin-arm64" ./cmd/netdeck-bridge
	cd bridge && CGO_ENABLED=0 GOOS=linux  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$(OUT_DIR)/netdeck-bridge-linux-arm64" ./cmd/netdeck-bridge
	cd bridge && CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$(OUT_DIR)/netdeck-bridge-linux-amd64" ./cmd/netdeck-bridge
	cd bridge && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -buildvcs=false -o "$(OUT_DIR)/netdeck-bridge-$(VERSION)-windows-amd64.exe" ./cmd/netdeck-bridge
	cp android/app/build/outputs/apk/debug/app-debug.apk "$(OUT_DIR)/netsight-mr-$(VERSION)-debug.apk"
	# T11: default release output is unsigned (Vibe Lab cloud / maintainer keystore signing).
	cp android/app/build/outputs/apk/release/app-release-unsigned.apk "$(OUT_DIR)/netsight-mr-$(VERSION)-release-unsigned.apk"
	cd "$(OUT_DIR)" && \
		tar -czf netdeck-bridge-$(VERSION)-darwin-arm64.tar.gz netdeck-bridge-darwin-arm64 && \
		tar -czf netdeck-bridge-$(VERSION)-linux-arm64.tar.gz netdeck-bridge-linux-arm64 && \
		tar -czf netdeck-bridge-$(VERSION)-linux-amd64.tar.gz netdeck-bridge-linux-amd64 && \
		shasum -a 256 *.apk *.tar.gz netdeck-bridge-$(VERSION)-windows-amd64.exe > SHA256SUMS.txt
	@ls -lh "$(OUT_DIR)"

dev: build-bridge
	@set -euo pipefail; \
	./bridge/bin/netdeck-bridge -listen :9477 & \
	BRIDGE_PID=$$!; \
	trap 'kill $$BRIDGE_PID 2>/dev/null || true' EXIT INT TERM; \
	echo "netdeck-bridge (live) running on http://127.0.0.1:9477 (PID $$BRIDGE_PID)"; \
	cd web && npm run dev

lint-spatial:
	@if [ -z "$(SPATIAL_LINT)" ] || [ ! -f "$(SPATIAL_LINT)" ]; then \
		echo "spatial-lint not found at $(SPATIAL_LINT); set SPATIAL_LINT=/path/to/cli.mjs"; \
		exit 1; \
	fi
	node "$(SPATIAL_LINT)" --strict web
	node "$(SPATIAL_LINT)" --strict android

audit: audit-ip entry-guard i18n-check asset-audit
	@python3 .github/scripts/zero_leak_audit.py

audit-ip:
	@python3 .github/scripts/ip_word_audit.py

i18n-check:
	@python3 .github/scripts/i18n_check.py
	@python3 -m unittest discover -s .github/scripts -p 'test_i18n_check.py' -v >/dev/null

asset-audit:
	@python3 .github/scripts/asset_audit.py
	@python3 -m unittest discover -s .github/scripts -p 'test_asset_audit.py' -v >/dev/null

entry-guard:
	@python3 .github/scripts/entry_guard.py
