SHELL := /bin/bash
export PATH := /usr/local/go/bin:$(HOME)/go/bin:$(PATH)

NDK_VERSION ?= 27.0.12077973
ANDROID_API  ?= 24
AAR_OUT ?= build
PKG := github.com/TeamShryne/medio-core/android

.PHONY: help
help:
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

.PHONY: tools
tools: ## Install gomobile/gobind toolchain
	go install golang.org/x/mobile/cmd/gomobile@latest
	go install golang.org/x/mobile/cmd/gobind@latest
	$(MAKE) deps

.PHONY: deps
deps: ## Record the bind tool dependency in go.mod
	go get -tool golang.org/x/mobile/cmd/gobind
	go mod tidy

.PHONY: test
test: ## Run offline tests (library + android binding)
	go test ./...

.PHONY: bindings
bindings: ## Generate Java bindings only (no NDK needed)
	gobind -lang=java -outdir=$(AAR_OUT)/java $(PKG)
	@echo "-> $(AAR_OUT)/java (check Session.java covers every method)"

.PHONY: aar
aar: ## Build the Android .aar consumed by the app
	mkdir -p $(AAR_OUT)
	ANDROID_NDK_HOME=$${ANDROID_HOME:-$$HOME/Android/Sdk}/ndk/$(NDK_VERSION) \
	gomobile bind \
		-target=android \
		-androidapi $(ANDROID_API) \
		-o $(AAR_OUT)/ytmusic.aar \
		$(PKG)
	@echo "-> $(AAR_OUT)/ytmusic.aar"

.PHONY: check
check: test vet ## test + vet
	@echo "check ok"

.PHONY: vet
vet:
	gofmt -l .
	go vet ./...

.PHONY: clean
clean:
	rm -rf $(AAR_OUT)
