CORE_REPO := https://github.com/prusa3d/prusa-connect.git
CORE_REF := v0.1.0-beta.3
CORE_COMMIT := 8093c2177599e245d4ff8aac558e201fd8fa5dde
NAMESPACE := com.github.aux.jrx-code.printables-collections-connect
NAME := printables-collections
VERSION := $(shell awk '/^version:/{print $$2}' module.yaml)
PLATFORMS := linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64 windows_arm64
ARCHIVE := release/$(NAMESPACE)-$(VERSION).tar.gz
export CI := true

.PHONY: core go-check ui-build ui-check check release release-local

.core/.git:
	git -c advice.detachedHead=false clone --depth 1 --branch $(CORE_REF) $(CORE_REPO) .core

core: .core/.git
	@test "$$(git -C .core rev-parse HEAD)" = '$(CORE_COMMIT)'
	cd .core/packages/typescript && pnpm install --frozen-lockfile && pnpm run build
	cd .core/packages/svelte && pnpm install --frozen-lockfile && pnpm run build

go-check:
	go vet ./...
	go test -race ./...

ui-build: core
	cd ui && pnpm install --frozen-lockfile && pnpm run build

ui-check: ui-build
	cd ui && pnpm run check

check: go-check ui-check

release: ui-build
	./scripts/package.sh $(ARCHIVE) $(NAME) $(PLATFORMS)

release-local: ui-build
	./scripts/package.sh $(ARCHIVE:.tar.gz=-local.tar.gz) $(NAME) "$$(go env GOOS)_$$(go env GOARCH)"
