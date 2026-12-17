GO ?= go
VERSION ?= 0.2.3
GOOS := $(shell $(GO) env GOOS)
GOARCH := $(shell $(GO) env GOARCH)
EXT := $(if $(filter darwin,$(GOOS)),dylib,$(if $(filter windows,$(GOOS)),dll,so))
ARTIFACT := dist/$(GOOS)/$(GOARCH)/chatgpt-upstream.$(EXT)
PLUGIN_DIR ?= plugins

.PHONY: all build test install clean
all: build
build:
	mkdir -p $(dir $(ARTIFACT))
	CGO_ENABLED=1 $(GO) build -trimpath -tags production -buildmode=c-shared -ldflags '-X main.version=$(VERSION)' -o $(ARTIFACT) ./cmd/chatgpt-upstream
test:
	CGO_ENABLED=1 $(GO) test ./...
install: build
	mkdir -p "$(PLUGIN_DIR)"
	cp "$(ARTIFACT)" "$(PLUGIN_DIR)/"
clean:
	rm -rf dist
