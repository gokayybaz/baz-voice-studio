# BAZ Voice Studio — geliştirme komutları
# Kullanım: make <hedef>   ·   Tüm hedefler: make help

SHELL := /bin/bash
.DEFAULT_GOAL := help

.PHONY: help doctor test-repo test

help: ## Kullanılabilir komutları listeler
	@awk 'BEGIN {FS = ":.*##"; printf "BAZ Voice Studio\n\nKomutlar:\n"} \
		/^[a-zA-Z0-9_-]+:.*##/ { printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

doctor: ## Geliştirme ortamını ve araç sürümlerini kontrol eder
	@bash scripts/doctor.sh

test-repo: ## Repo bütünlüğünü ve .gitignore korumalarını test eder
	@bash scripts/test-repo.sh

test: test-repo ## Tüm testleri çalıştırır (servisler eklendikçe genişler)

# Aşağıdaki hedefler ilgili spike'larda eklenecek:
#   dev        → 01.02–01.04 (frontend, backend, ai-engine birlikte)
#   infra-up   → 01.05 (PostgreSQL + Redis)
#   migrate    → 01.05
#   lint, typecheck, build → her servis spike'ında
