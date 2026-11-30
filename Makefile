GO ?= go
APP := markdown-preview
APP_ALIAS := mdpeek

.DEFAULT_GOAL := build

WINDOWS_TARGETS := windows-amd64 windows-arm64
LINUX_TARGETS := linux-amd64 linux-arm64
MACOS_TARGETS := darwin-amd64 darwin-arm64
TARGETS := $(WINDOWS_TARGETS) $(LINUX_TARGETS) $(MACOS_TARGETS)

.PHONY: build $(APP_ALIAS) test release windows linux macos clean $(TARGETS)

define build-binary
CGO_ENABLED=0 GOOS=$(1) GOARCH=$(2) $(GO) build -mod=readonly -trimpath -o "dist/$(3)$(if $(filter windows,$(1)),.exe)" .
endef

build: | dist
	$(call build-binary,$(shell $(GO) env GOHOSTOS),$(shell $(GO) env GOHOSTARCH),$(APP)-$(shell $(GO) env GOHOSTOS)-$(shell $(GO) env GOHOSTARCH))

$(APP_ALIAS): | dist
	$(call build-binary,$(shell $(GO) env GOHOSTOS),$(shell $(GO) env GOHOSTARCH),$(APP_ALIAS))

test:
	$(GO) test -mod=readonly ./...

release: windows linux macos
windows: $(WINDOWS_TARGETS)
linux: $(LINUX_TARGETS)
macos: $(MACOS_TARGETS)

$(TARGETS): | dist
	$(call build-binary,$(word 1,$(subst -, ,$@)),$(word 2,$(subst -, ,$@)),$(APP)-$@)

dist:
	mkdir -p dist

clean:
	rm -rf dist
