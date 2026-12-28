.PHONY: build build-all licenses clean test test-race test-cover test-verbose bench run fmt vet complexity lint help

BINARY_NAME=btk-sorgu
BUILD_DIR=bin
DIST_DIR=dist
GOOS=$(shell go env GOOS)
GOARCH=$(shell go env GOARCH)
# ".exe" on Windows, empty on other systems
GOEXE=$(shell go env GOEXE)
BINARY=$(BUILD_DIR)/$(BINARY_NAME)_$(GOOS)_$(GOARCH)$(GOEXE)
# A tag name can hold shell characters and comes from every fetched repository, so only
# the characters of a version stay.
VERSION=$(shell (git describe --tags --always --dirty 2>/dev/null || echo "0.0.0") | tr -cd 'A-Za-z0-9._+-')
# The program prints its own "v" before the version, so drop the one of the tag.
LDFLAGS=-s -w -X 'main.Version=$(VERSION:v%=%)'

build:
	@mkdir -p $(BUILD_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

build-all:
	@mkdir -p $(DIST_DIR)
	@echo "Building for all platforms..."
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-windows-amd64.exe .
	GOOS=windows GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-windows-arm64.exe .
	GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-linux-amd64 .
	GOOS=linux   GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-linux-arm64 .
	GOOS=darwin  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-darwin-amd64 .
	GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY_NAME)-darwin-arm64 .
	@echo "Done. Output: $(DIST_DIR)/"

# Collects the license texts of Go and of every module in the released binaries, because
# their licenses require the text beside a binary. The platforms use different modules, so
# the list covers all of build-all. Fails when a component has no license file. Homebrew
# keeps the license of Go one directory above GOROOT.
licenses:
	@mkdir -p $(DIST_DIR)
	@set -e; export LC_ALL=C; out=$(DIST_DIR)/THIRD_PARTY_LICENSES.txt; \
	goroot=$$(go env GOROOT); [ -f "$$goroot/LICENSE" ] || goroot=$$goroot/..; \
	mods=$$(for t in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do \
		GOOS=$${t%/*} GOARCH=$${t#*/} go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' . || exit 1; \
	done); \
	{ echo "Go standard library $$(go env GOVERSION)|$$goroot"; echo "$$mods" | sort -u; } | \
	while IFS='|' read -r name dir; do \
		[ -n "$$name" ] || continue; \
		files=$$(find "$$dir" -maxdepth 1 -type f \( -iname 'LICEN[CS]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) | sort); \
		[ -n "$$files" ] || { echo "No license file found: $$name" >&2; exit 1; }; \
		printf '%s\n%s\n%s\n\n' "================================================================" "$$name" "================================================================"; \
		echo "$$files" | while read -r f; do cat "$$f"; echo; done; \
	done > $$out.tmp; \
	mv $$out.tmp $$out; \
	echo "License texts written: $$out"

clean:
	rm -rf $(BUILD_DIR) $(DIST_DIR)
	go clean

test:
	go test ./...

test-race:
	go test -race ./...

test-cover:
	go test -cover ./...

test-verbose:
	go test -v ./...

bench:
	go test -bench=. -benchmem ./...

run: build
	./$(BINARY)

fmt:
	go fmt ./...

vet:
	go vet ./...

complexity:
	golangci-lint run

lint: fmt vet complexity

help:
	@echo "Available targets:"
	@echo "  build        - Build the binary to bin/"
	@echo "  build-all    - Cross-compile for all platforms to dist/"
	@echo "  licenses     - Collect the license texts of the linked modules in dist/"
	@echo "  clean        - Remove build artifacts"
	@echo "  test         - Run all tests"
	@echo "  test-race    - Run tests with race detector"
	@echo "  test-cover   - Run tests with coverage"
	@echo "  test-verbose - Run tests with verbose output"
	@echo "  bench        - Run benchmarks"
	@echo "  run          - Build and run (TUI mode)"
	@echo "  fmt          - Format code"
	@echo "  vet          - Run go vet"
	@echo "  complexity   - Check the complexity limit (needs golangci-lint v2)"
	@echo "  lint         - Run fmt, vet and complexity"
