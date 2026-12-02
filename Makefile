GO ?= go
GOFMT ?= gofmt
VERSION ?= development
.PHONY: help fmt fmt-check vet test test-race coverage build check smoke clean verify sbom vuln secrets
help:
	@echo 'fmt: format Go sources; fmt-check: reject unformatted sources'
	@echo 'vet: static checks; test: offline tests; test-race: race detector'
	@echo 'coverage: coverage.out/html; build: bin/gatewaycore'
	@echo 'check: fmt-check vet test build verify; smoke: counted localhost HTTP test'
	@echo 'verify: module verification; sbom: CycloneDX inventory to stdout'
	@echo 'vuln: pinned govulncheck on PATH; secrets: pinned gitleaks on PATH'
	@echo 'clean: remove only bin/gatewaycore, coverage.out and coverage.html'
fmt:
	$(GO) fmt ./...
fmt-check:
	@test -z "$$($(GOFMT) -l $$(git ls-files '*.go'))"
vet:
	$(GO) vet ./...
test:
	$(GO) test -count=1 ./...
test-race:
	$(GO) test -race -count=1 ./...
coverage:
	$(GO) test -count=1 -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out
	$(GO) tool cover -html=coverage.out -o coverage.html
build:
	mkdir -p bin
	$(GO) build -trimpath -ldflags '-X github.com/puchkovs/gateway-core/internal/cli.Version=$(VERSION)' -o bin/gatewaycore ./cmd/gatewaycore
verify:
	$(GO) mod verify
check: fmt-check vet test build verify
smoke:
	$(GO) test -count=1 -run '^TestCountedHTTPSmoke$$' -v ./internal/testsupport
sbom:
	python3 scripts/sbom.py
vuln:
	govulncheck ./...
secrets:
	gitleaks git --redact --no-banner .
clean:
	rm -f -- bin/gatewaycore coverage.out coverage.html
	@rmdir bin 2>/dev/null || test -d bin || test ! -e bin
