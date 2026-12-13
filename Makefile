# BAZ Voice Studio — geliştirme komutları
# Kullanım: make <hedef>   ·   Tüm hedefler: make help

SHELL := /bin/bash
.DEFAULT_GOAL := help

VERSION ?= $(shell node -p "require('./package.json').version" 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
GO_PKG  := github.com/gokayybaz/baz-voice-studio/backend
GO_LDFLAGS := -s -w -X $(GO_PKG)/internal/version.Version=$(VERSION) -X $(GO_PKG)/internal/version.Commit=$(COMMIT)

.PHONY: help doctor test-repo test install web-dev web-build web-check \
	api-dev api-build api-test api-check

help: ## Kullanılabilir komutları listeler
	@awk 'BEGIN {FS = ":.*##"; printf "BAZ Voice Studio\n\nKomutlar:\n"} \
		/^[a-zA-Z0-9_-]+:.*##/ { printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

doctor: ## Geliştirme ortamını ve araç sürümlerini kontrol eder
	@bash scripts/doctor.sh

test-repo: ## Repo bütünlüğünü ve .gitignore korumalarını test eder
	@bash scripts/test-repo.sh

install: ## JS bağımlılıklarını kurar (pnpm workspace)
	pnpm install

# ── Web (Next.js) ────────────────────────────────────────────

web-dev: ## Web arayüzünü geliştirme modunda başlatır (http://localhost:3410)
	pnpm --filter @baz/frontend dev

web-build: ## Web arayüzünün production build'ini alır
	pnpm --filter @baz/frontend build

web-check: ## Web: typecheck + lint + format kontrolü + unit testler
	pnpm --filter @baz/frontend check

# ── API (Go) ─────────────────────────────────────────────────

api-dev: ## Go API'yi geliştirme modunda başlatır (http://127.0.0.1:8410)
	cd backend && go run ./cmd/server api

api-build: ## Go API binary'sini derler (backend/bin/baz-server)
	cd backend && go build -trimpath -ldflags "$(GO_LDFLAGS)" -o bin/baz-server ./cmd/server

api-test: ## Go testlerini race detector ile çalıştırır
	cd backend && go test -race -count=1 ./...

api-check: ## Go: format kontrolü + vet + golangci-lint + testler
	@bash scripts/check-gofmt.sh backend
	cd backend && go vet ./...
	cd backend && golangci-lint run ./...
	$(MAKE) api-test

# ── Tümü ─────────────────────────────────────────────────────

test: test-repo web-check api-check ## Tüm testleri çalıştırır (servisler eklendikçe genişler)

# Aşağıdaki hedefler ilgili spike'larda eklenecek:
#   dev        → 01.04 sonrası (frontend, backend, ai-engine birlikte)
#   infra-up   → 01.05 (PostgreSQL + Redis)
#   migrate    → 01.05
#   engine lint, test → 01.04
