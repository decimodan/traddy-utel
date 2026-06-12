#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

# shellcheck source=dev-lib.sh
source "$ROOT/scripts/dev-lib.sh"

DEV_DIR="$ROOT/.dev"
LOG_DIR="$DEV_DIR/logs"
PID_FILE="$DEV_DIR/pids"
BIN_DIR="$DEV_DIR/bin"
ENV_FILE="$ROOT/.env"

COMPOSE="docker compose"
if ! docker compose version >/dev/null 2>&1; then
  COMPOSE="docker-compose"
fi

ensure_env() {
  if [[ ! -f "$ENV_FILE" ]]; then
    dev_log "Creando .env desde .env.example"
    cp "$ROOT/.env.example" "$ENV_FILE"
  fi
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
  ensure_symbol "$ROOT"
  ensure_llm_model "$ROOT"
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
  export KAFKA_BROKERS REDIS_ADDR DATABASE_URL MOCK_LLM SYMBOL \
    OPENAI_API_KEY OPENAI_BASE_URL OPENAI_MODEL CRYPTO_DATA_DIR
}

ensure_docker() {
  if ! docker info >/dev/null 2>&1; then
    dev_err "Docker no está disponible."
    if command -v colima >/dev/null 2>&1; then
      dev_log "Intentando arrancar Colima..."
      colima start
    else
      dev_err "Inicia Docker Desktop o Colima y vuelve a ejecutar: make dev"
      exit 1
    fi
  fi
}

wait_for_postgres() {
  dev_log "Esperando PostgreSQL..."
  for _ in $(seq 1 30); do
    if $COMPOSE exec -T postgres pg_isready -U traddy -d traddy >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  dev_err "PostgreSQL no respondió a tiempo"
  exit 1
}

wait_for_kafka() {
  dev_log "Esperando Kafka..."
  for _ in $(seq 1 30); do
    if $COMPOSE exec -T kafka /opt/kafka/bin/kafka-broker-api-versions.sh \
      --bootstrap-server localhost:9092 >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  dev_err "Kafka no respondió a tiempo"
  exit 1
}

start_infra() {
  dev_log "Levantando infraestructura..."
  $COMPOSE up -d
  wait_for_postgres
  wait_for_kafka
  ensure_kafka_topics "$ROOT"
  chmod +x "$ROOT/scripts/ensure-schema.sh"
  "$ROOT/scripts/ensure-schema.sh" || dev_warn "ensure-schema con avisos"
  dev_log "Registrando connector Debezium..."
  chmod +x "$ROOT/scripts/register-connector.sh"
  "$ROOT/scripts/register-connector.sh" || dev_warn "register-connector con avisos (puede estar OK)"
  ensure_ollama "$ROOT" || true
}

wait_for_url() {
  local url="$1"
  local label="$2"
  local max="${3:-60}"
  for _ in $(seq 1 "$max"); do
    if curl -sf "$url" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  dev_warn "$label no respondió en ${max}s"
  return 1
}

main() {
  ensure_env
  ensure_docker
  mkdir -p "$LOG_DIR" "$BIN_DIR"

  ensure_deps "$ROOT"
  ensure_crypto_data "$ROOT"

  dev_log "Deteniendo servicios previos..."
  stop_app_services "$ROOT"
  : > "$PID_FILE"

  start_infra
  build_go_services "$ROOT"

  start_daemon "market-simulator" "$LOG_DIR/market-simulator.log" "$PID_FILE" \
    "${BIN_DIR}/market-simulator"
  start_daemon "signal-processor" "$LOG_DIR/signal-processor.log" "$PID_FILE" \
    "${BIN_DIR}/signal-processor"
  start_daemon "llm-analyst" "$LOG_DIR/llm-analyst.log" "$PID_FILE" \
    "${BIN_DIR}/llm-analyst"
  start_daemon "chart-api" "$LOG_DIR/chart-api.log" "$PID_FILE" \
    "${BIN_DIR}/chart-api"

  # npm desde el directorio del dashboard
  start_daemon "dashboard" "$LOG_DIR/dashboard.log" "$PID_FILE" \
    bash -c "cd '${ROOT}/web/dashboard' && npm run dev -- --host"

  api_ok=0
  dash_ok=0
  wait_for_url "http://localhost:8080/health" "chart-api" 30 && api_ok=1
  wait_for_url "http://localhost:3000" "dashboard" 30 && dash_ok=1

  echo ""
  if [[ $api_ok -eq 1 && $dash_ok -eq 1 ]]; then
    dev_log "Lab listo"
  else
    dev_warn "Lab con advertencias — revisa $LOG_DIR/"
    dev_warn "  tail -f $LOG_DIR/chart-api.log"
    dev_warn "  tail -f $LOG_DIR/dashboard.log"
  fi
  echo "  Dashboard:  http://localhost:3000"
  echo "  API:        http://localhost:8080/health"
  echo "  Kafka UI:   http://localhost:8090"
  echo "  Debezium:   http://localhost:8083"
  echo "  Ollama:     http://localhost:11434/v1 (${OPENAI_MODEL:-$DEFAULT_OLLAMA_MODEL})"
  echo ""
  echo "  Validar:    make validate"
  echo "  Detener:    make dev-stop"
}

main "$@"
