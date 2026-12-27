# Use the Go toolchain selected by go.mod, including its gofmt and MyGo CLI.
export CGO_ENABLED := 0
GOFMT := $(shell go env GOROOT)/bin/gofmt
OUT ?= build/release
BUNDLE_DIR := $(OUT)/darwin-universal
APP := $(BUNDLE_DIR)/iOS Location.app
NOTICES := THIRD_PARTY_NOTICES.txt

.PHONY: check generate fmt vet test race run build verify-build

check: vet test

generate:
	go tool mygo generate .

fmt:
	"$(GOFMT)" -w main.go internal

vet:
	@files=$$("$(GOFMT)" -l main.go internal) || exit 1; \
		if [ -n "$$files" ]; then echo "Run make fmt for:"; echo "$$files"; exit 1; fi
	go mod tidy -diff
	go mod verify
	go tool mygo vet .

test:
	go test -count=1 ./...

race:
	CGO_ENABLED=1 go test -race -shuffle=on -count=1 ./...

run:
	go run .

# Ad hoc signing only. A local build never uploads or notarizes an app.
build:
	mkdir -p "$(OUT)"
	bash scripts/third-party-notices.sh > "$(OUT)/$(NOTICES)"
	cp "$(OUT)/$(NOTICES)" "resources/$(NOTICES)"
	go tool mygo build -platform darwin/universal -sign - -o "$(OUT)" .

verify-build: build
	lipo "$(APP)/Contents/MacOS/iOS Location" -verify_arch arm64
	lipo "$(APP)/Contents/MacOS/iOS Location" -verify_arch x86_64
	codesign --verify --deep --strict "$(APP)"
	cmp "$(OUT)/$(NOTICES)" "$(APP)/Contents/Resources/$(NOTICES)"
	@set -eu; \
		version=$$(plutil -extract version raw mygo.json); \
		test "$$(plutil -extract CFBundleShortVersionString raw "$(APP)/Contents/Info.plist")" = "$$version"; \
		cd "$(BUNDLE_DIR)"; \
		dmg="ios-location-$$version.dmg"; \
		hdiutil verify "$$dmg"; \
		shasum -a 256 "$$dmg" > "$$dmg.sha256"; \
		shasum -a 256 -c "$$dmg.sha256"
