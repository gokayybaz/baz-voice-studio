# BAZ Voice Studio — geliştirme komutları
# Kullanım: make <hedef>   ·   Tüm hedefler: make help

SHELL := /bin/bash
.DEFAULT_GOAL := help

VERSION ?= $(shell node -p "require('./package.json').version" 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
GO_PKG  := github.com/gokayybaz/baz-voice-studio/backend
GO_LDFLAGS := -s -w -X $(GO_PKG)/internal/version.Version=$(VERSION) -X $(GO_PKG)/internal/version.Commit=$(COMMIT)
SQLC_IMAGE := sqlc/sqlc:1.31.1
OAPI_CODEGEN := go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
COMPOSE    := docker compose --env-file $(if $(wildcard .env),.env,.env.example)

.PHONY: help doctor setup dev test-repo test install web-dev web-build web-check web-e2e smoke \
	api-dev api-build api-test api-check engine-dev engine-test engine-check \
	infra-up infra-down infra-logs infra-ps migrate migrate-down migrate-status \
	db-generate db-check test-integration test-all contracts-generate contracts-check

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

dev: ## Tüm servisleri birlikte başlatır: altyapı + engine (8420) + API (8410) + web (3410)
	@bash scripts/dev.sh

web-dev: ## Web arayüzünü geliştirme modunda başlatır (http://localhost:3410)
	pnpm --filter @baz/frontend dev

web-build: ## Web arayüzünün production build'ini alır
	pnpm --filter @baz/frontend build

web-check: ## Web: typecheck + lint + format kontrolü + unit testler
	pnpm --filter @baz/frontend check

web-e2e: web-build ## Web: production build + Playwright uçtan uca testleri (gezinme, dil, a11y)
	pnpm --filter @baz/frontend test:e2e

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

# ── Altyapı (Docker) ve veritabanı ──────────────────────────

infra-up: ## PostgreSQL ve Redis'i başlatır, sağlıklı olmalarını bekler
	$(COMPOSE) up -d --wait postgres redis

infra-down: ## Altyapı konteynerlerini durdurur (veriler volume'da korunur)
	$(COMPOSE) down

infra-logs: ## Altyapı loglarını izler
	$(COMPOSE) logs -f

infra-ps: ## Altyapı servislerinin durumunu gösterir
	$(COMPOSE) ps

migrate: ## Bekleyen veritabanı migration'larını uygular
	cd backend && go run ./cmd/server migrate up

migrate-down: ## Son migration'ı geri alır
	cd backend && go run ./cmd/server migrate down

migrate-status: ## Migration durumunu listeler
	cd backend && go run ./cmd/server migrate status

db-generate: ## SQL sorgularından Go kodunu üretir (sqlc, Docker ile)
	docker run --rm -v "$(CURDIR)/backend":/src -w /src $(SQLC_IMAGE) generate

db-check: ## Üretilmiş sqlc kodunun güncel olduğunu doğrular
	docker run --rm -v "$(CURDIR)/backend":/src -w /src $(SQLC_IMAGE) diff
	docker run --rm -v "$(CURDIR)/backend":/src -w /src $(SQLC_IMAGE) vet

smoke: ## Gerçek yığın smoke testi: altyapı + API + engine + web, Playwright (önce: make setup)
	@bash scripts/smoke.sh

test-integration: ## PostgreSQL ve Redis entegrasyon testleri (önce: make infra-up)
	cd backend && BAZ_REQUIRE_DB_TESTS=1 go test -race -count=1 ./internal/database/... ./internal/queue/... ./internal/registry/... ./internal/modules/models/... ./internal/download/... ./internal/install/...

# ── Sözleşmeler (contracts/) ─────────────────────────────────

contracts-generate: ## Sözleşmelerden Go ve TypeScript kodunu üretir, katalog şemasını backend'e kopyalar
	cd backend && $(OAPI_CODEGEN) -config oapi/api.yaml -o internal/contracts/apigen/apigen.gen.go ../contracts/openapi.yaml
	cd backend && $(OAPI_CODEGEN) -config oapi/engine.yaml -o internal/engine/enginegen/enginegen.gen.go ../contracts/engine.openapi.yaml
	pnpm --filter @baz/frontend api:generate
	cp contracts/registry.schema.json backend/internal/registry/schema.json

contracts-check: ## Üretilmiş kodun sözleşmelerle güncel olduğunu ve .env sözleşmesini doğrular
	@bash scripts/check-contracts.sh
	cd ai-engine && uv run python ../scripts/check_env_contract.py

# ── AI Engine (Python) ───────────────────────────────────────

engine-dev: ## AI engine'i geliştirme modunda başlatır (http://127.0.0.1:8420)
	cd ai-engine && uv run baz-engine

engine-test: ## AI engine testlerini çalıştırır
	cd ai-engine && uv run pytest

engine-check: ## Engine: ruff lint + format kontrolü + mypy (strict) + testler
	cd ai-engine && uv run ruff check . ../scripts
	cd ai-engine && uv run ruff format --check . ../scripts
	cd ai-engine && uv run mypy app tests
	$(MAKE) engine-test

# ── Tümü ─────────────────────────────────────────────────────

test: test-repo contracts-check web-check api-check engine-check ## Birim testleri ve statik kontroller (Docker gerektirmez)

test-all: test db-check test-integration web-e2e ## test + sqlc tutarlılığı + entegrasyon testleri + uçtan uca testler

# Aşağıdaki hedefler ilgili spike'larda eklenecek:
#   dev        → frontend, backend, ai-engine birlikte
#   Redis      → 01.06
