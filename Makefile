# BAZ Voice Studio — geliştirme komutları
# Kullanım: make <hedef>   ·   Tüm hedefler: make help

SHELL := /bin/bash
.DEFAULT_GOAL := help

.PHONY: help doctor test-repo test install web-dev web-build web-check

help: ## Kullanılabilir komutları listeler
	@awk 'BEGIN {FS = ":.*##"; printf "BAZ Voice Studio\n\nKomutlar:\n"} \
		/^[a-zA-Z0-9_-]+:.*##/ { printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

doctor: ## Geliştirme ortamını ve araç sürümlerini kontrol eder
	@bash scripts/doctor.sh

test-repo: ## Repo bütünlüğünü ve .gitignore korumalarını test eder
	@bash scripts/test-repo.sh

install: ## JS bağımlılıklarını kurar (pnpm workspace)
	pnpm install

web-dev: ## Web arayüzünü geliştirme modunda başlatır (http://localhost:3000)
	pnpm --filter @baz/frontend dev

web-build: ## Web arayüzünün production build'ini alır
	pnpm --filter @baz/frontend build

web-check: ## Web: typecheck + lint + format kontrolü + unit testler
	pnpm --filter @baz/frontend check

test: test-repo web-check ## Tüm testleri çalıştırır (servisler eklendikçe genişler)

# Aşağıdaki hedefler ilgili spike'larda eklenecek:
#   dev        → 01.04 sonrası (frontend, backend, ai-engine birlikte)
#   infra-up   → 01.05 (PostgreSQL + Redis)
#   migrate    → 01.05
#   backend/engine lint, test, build → 01.03, 01.04
