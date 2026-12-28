PACKAGES ?= atomicwriter capability devices mountinfo mount reexec sequential signal symlink user userns
CROSS ?= linux/arm linux/arm64 linux/ppc64le linux/s390x \
	freebsd/amd64 openbsd/amd64 darwin/amd64 darwin/arm64 windows/amd64
SUDO ?= sudo -n
test test-workspace: RUN_VIA_SUDO = $(shell $(SUDO) true && echo -exec \"$(SUDO)\")

.PHONY: all
all: clean lint test cross

.PHONY: clean
clean:
	$(RM) */coverage.txt

.PHONY: foreach
foreach: ## Run $(CMD) for every module.
	@if test -z '$(CMD)'; then \
		echo 'Usage: make foreach CMD="commands to run for every module"'; \
		exit 1; \
	fi
	set -eu; \
	for p in $(PACKAGES); do \
		(cd $$p; $(CMD);) \
	done

.PHONY: test
test: test-workspace
test: CMD=go test $(RUN_VIA_SUDO) -v -coverprofile=coverage.txt -covermode=atomic ./...
test: foreach

# Test modules together in a workspace to catch compatibility issues
# between local modules before new versions are released.
.PHONY: test-workspace
test-workspace:
	@set -eu; \
	tmp=$$(mktemp -d "$(CURDIR)/.go-work.XXXXXXXX"); \
	trap 'rm -rf "$$tmp"' EXIT; \
	export GOWORK="$$tmp/go.work"; \
	go work init $(abspath $(PACKAGES)); \
	cat "$$GOWORK"; \
	: "Serialize tests to prevent mount tests from interfering with mountinfo tests"; \
	go test $(RUN_VIA_SUDO) -p 1 -v $(addsuffix /...,$(addprefix github.com/moby/sys/,$(PACKAGES)))

.PHONY: golangci-lint-version
golangci-lint-version:
	golangci-lint version

.PHONY: lint
lint: golangci-lint-version
lint: CMD=go mod download; golangci-lint run
lint: foreach

.PHONY: cross
cross:
	set -eu; \
	for osarch in $(CROSS); do \
		export GOOS=$${osarch%/*} GOARCH=$${osarch#*/}; \
		echo "# building for $$GOOS/$$GOARCH"; \
		for p in $(PACKAGES); do \
			(cd $$p; go build ./...); \
		done; \
	done
