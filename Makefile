# BAZ Voice Studio — geliştirme komutları
# Kullanım: make <hedef>   ·   Tüm hedefler: make help

SHELL := /bin/bash
.DEFAULT_GOAL := help

VERSION ?= $(shell node -p "require('./package.json').version" 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
GO_PKG  := github.com/gokayybaz/baz-voice-studio/backend
GO_LDFLAGS := -s -w -X $(GO_PKG)/internal/version.Version=$(VERSION) -X $(GO_PKG)/internal/version.Commit=$(COMMIT)

.PHONY: help doctor setup test-repo test install web-dev web-build web-check \
	api-dev api-build api-test api-check engine-dev engine-test engine-check

help: ## Kullanılabilir komutları listeler
	@awk 'BEGIN {FS = ":.*##"; printf "BAZ Voice Studio\n\nKomutlar:\n"} \
		/^[a-zA-Z0-9_-]+:.*##/ { printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

doctor: ## Geliştirme ortamını ve araç sürümlerini kontrol eder
	@bash scripts/doctor.sh

test-repo: ## Repo bütünlüğünü ve .gitignore korumalarını test eder
	@bash scripts/test-repo.sh

setup: ## .env dosyasını hazırlar ve engine token'ı üretir (güvenle tekrar çalıştırılabilir)
	@bash scripts/setup-env.sh

install: ## Tüm bağımlılıkları kurar (pnpm workspace + AI engine uv ortamı)
	pnpm install
	cd ai-engine && uv sync --frozen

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

# ── AI Engine (Python) ───────────────────────────────────────

engine-dev: ## AI engine'i geliştirme modunda başlatır (http://127.0.0.1:8420)
	cd ai-engine && uv run baz-engine

engine-test: ## AI engine testlerini çalıştırır
	cd ai-engine && uv run pytest

engine-check: ## Engine: ruff lint + format kontrolü + mypy (strict) + testler
	cd ai-engine && uv run ruff check .
	cd ai-engine && uv run ruff format --check .
	cd ai-engine && uv run mypy app tests
	$(MAKE) engine-test

# ── Tümü ─────────────────────────────────────────────────────

test: test-repo web-check api-check engine-check ## Tüm testleri çalıştırır (servisler eklendikçe genişler)

# Aşağıdaki hedefler ilgili spike'larda eklenecek:
#   dev        → 01.04 sonrası (frontend, backend, ai-engine birlikte)
#   infra-up   → 01.05 (PostgreSQL + Redis)
#   migrate    → 01.05
