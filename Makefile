IMAGE ?= ghcr.io/mrlinqu/ltsocks
TAG ?= latest
PLATFORM ?= linux/amd64
PLATFORMS ?= linux/amd64,linux/arm64
GO_VERSION ?= 1.26
LDFLAGS ?= -s -w
PROJECT_ID ?= ltsocks
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT_SHA ?= $(shell git rev-parse HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

APP_LDFLAGS = $(LDFLAGS) \
	-X github.com/mrlinqu/ltsocks/internal/buildinfo.ProjectID=$(PROJECT_ID) \
	-X github.com/mrlinqu/ltsocks/internal/buildinfo.Version=$(VERSION) \
	-X github.com/mrlinqu/ltsocks/internal/buildinfo.CommitSHA=$(COMMIT_SHA) \
	-X github.com/mrlinqu/ltsocks/internal/buildinfo.BuildDate=$(BUILD_DATE)
DOCKER ?= docker
GO ?= go

.PHONY: help fmt test build clean docker-build docker-push docker-run

help:
	@printf '%s\n' \
		'fmt          Format Go source files' \
		'test         Run Go tests' \
		'build        Build the ltsocks executable into bin/' \
		'docker-build Build a local image (PLATFORM and TAG can be overridden)' \
		'docker-push  Build and push a multi-platform image (IMAGE, TAG, PLATFORMS)' \
		'docker-run   Run the image and publish SOCKS5 and metrics ports' \
		'clean        Remove local build output'

fmt:
	gofmt -w ./cmd ./internal

test:
	$(GO) test ./...

build:
	mkdir -p bin
	$(GO) build -trimpath -ldflags "$(APP_LDFLAGS)" -o bin/ltsocks ./cmd/ltsocks

docker-build:
	$(DOCKER) buildx build --build-arg GO_VERSION=$(GO_VERSION) --build-arg PROJECT_ID=$(PROJECT_ID) --build-arg VERSION=$(VERSION) --build-arg COMMIT_SHA=$(COMMIT_SHA) --build-arg BUILD_DATE=$(BUILD_DATE) --platform $(PLATFORM) --tag $(IMAGE):$(TAG) --load .

docker-push:
	$(DOCKER) buildx build --build-arg GO_VERSION=$(GO_VERSION) --build-arg PROJECT_ID=$(PROJECT_ID) --build-arg VERSION=$(VERSION) --build-arg COMMIT_SHA=$(COMMIT_SHA) --build-arg BUILD_DATE=$(BUILD_DATE) --platform $(PLATFORMS) --tag $(IMAGE):$(TAG) --push .

docker-run:
	$(DOCKER) run --rm --name ltsocks -p 1080:1080 -p 9090:9090 $(IMAGE):$(TAG)

clean:
	rm -rf bin
