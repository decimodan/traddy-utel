.PHONY: up down logs ps test deps register-connector seed \
	run-simulator run-processor run-llm run-api run-dashboard run-all \
	dev dev-stop fetch-crypto ollama-up use-ollama validate health

COMPOSE := $(shell docker compose version >/dev/null 2>&1 && echo "docker compose" || echo "docker-compose")
SERVICES_DIR := services
DASHBOARD_DIR := web/dashboard

# Cargar .env si existe
ifneq (,$(wildcard ./.env))
  include .env
  export
endif

up:
	$(COMPOSE) up -d
	@echo "Infra levantada. Espera ~30s y ejecuta: make register-connector"
	@echo "Kafka UI: http://localhost:8090"

down:
	$(COMPOSE) down

down-clean:
	$(COMPOSE) down -v

logs:
	$(COMPOSE) logs -f

ps:
	$(COMPOSE) ps

deps:
	cd $(SERVICES_DIR) && go mod tidy
	cd $(DASHBOARD_DIR) && npm install

test:
	cd $(SERVICES_DIR) && go test ./internal/indicators/...

register-connector:
	@chmod +x scripts/register-connector.sh
	@./scripts/register-connector.sh

seed:
	@chmod +x scripts/seed-from-csv.sh
	@./scripts/seed-from-csv.sh

run-simulator:
	cd $(SERVICES_DIR)/market-simulator && go run .

run-processor:
	cd $(SERVICES_DIR)/signal-processor && go run .

run-llm:
	cd $(SERVICES_DIR)/llm-analyst && go run .

run-api:
	cd $(SERVICES_DIR)/chart-api && go run .

run-dashboard:
	cd $(DASHBOARD_DIR) && npm run dev

run-all:
	@echo "Usa 'make dev' para levantar todo en un solo comando."
	@echo "O levanta cada servicio en terminales separadas:"
	@echo "  make run-simulator"
	@echo "  make run-processor"
	@echo "  make run-llm"
	@echo "  make run-api"
	@echo "  make run-dashboard"

fetch-crypto:
	cd tools/fetch-crypto && go run . -out ../../data/crypto -years 5

dev:
	@chmod +x scripts/dev.sh scripts/dev-lib.sh scripts/dev-stop.sh
	@./scripts/dev.sh

dev-stop:
	@chmod +x scripts/dev-stop.sh scripts/dev-lib.sh
	@./scripts/dev-stop.sh

dev-restart: dev-stop dev

ollama-up:
	@chmod +x scripts/ollama-setup.sh
	@./scripts/ollama-setup.sh

use-ollama:
	@chmod +x scripts/use-ollama.sh
	@./scripts/use-ollama.sh

validate:
	@chmod +x scripts/validate.sh scripts/dev-lib.sh
	@./scripts/validate.sh

health:
	@curl -sf http://localhost:8080/health | jq . || echo "chart-api no disponible"
	@curl -sf http://localhost:8083/ || echo "debezium no disponible"
	@curl -sf http://localhost:8090/actuator/health | jq . || echo "kafbat-ui no disponible"
