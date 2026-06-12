#!/usr/bin/env bash
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

# shellcheck source=dev-lib.sh
source "$ROOT/scripts/dev-lib.sh"

ENV_FILE="$ROOT/.env"
PASS=0
FAIL=0
WARN=0

if [[ -f "$ENV_FILE" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
fi

SYMBOL="${SYMBOL:-BTC}"
CRYPTO_SYMBOL="${SYMBOL}"
MODEL="${OPENAI_MODEL:-${OLLAMA_MODEL:-llama3.2:1b}}"
MOCK_LLM="${MOCK_LLM:-false}"

if [[ ! -f "${ROOT}/data/crypto/${CRYPTO_SYMBOL}.json" ]]; then
  CRYPTO_SYMBOL="BTC"
fi

COMPOSE="docker compose"
if ! docker compose version >/dev/null 2>&1; then
  COMPOSE="docker-compose"
fi

val_ok() {
  printf '  \033[1;32m[ok]\033[0m   %s\n' "$*"
  PASS=$((PASS + 1))
}

val_fail() {
  printf '  \033[1;31m[fail]\033[0m %s\n' "$*"
  FAIL=$((FAIL + 1))
}

val_warn() {
  printf '  \033[1;33m[warn]\033[0m %s\n' "$*"
  WARN=$((WARN + 1))
}

section() {
  echo ""
  printf '\033[1m%s\033[0m\n' "$1"
}

http_ok() {
  curl -sf --max-time 5 "$1" >/dev/null 2>&1
}

compose_running() {
  local svc="$1"
  $COMPOSE ps --status running --format '{{.Service}}' 2>/dev/null | grep -qx "$svc"
}

daemon_alive() {
  local name="$1"
  local pid_file="${ROOT}/.dev/pids"
  [[ -f "$pid_file" ]] || return 1
  local pid
  pid=$(awk -v n="$name" '$1 == n { print $2; exit }' "$pid_file")
  [[ -n "${pid:-}" ]] && kill -0 "$pid" 2>/dev/null
}

pg_query() {
  $COMPOSE exec -T postgres psql -U traddy -d traddy -tAc "$1" 2>/dev/null | tr -d '[:space:]'
}

redis_get() {
  $COMPOSE exec -T redis redis-cli GET "$1" 2>/dev/null | tr -d '\r'
}

check_docker() {
  section "Infraestructura Docker"
  if docker info >/dev/null 2>&1; then
    val_ok "Docker disponible"
  else
    val_fail "Docker no está corriendo"
    return
  fi

  for svc in postgres redis kafka debezium kafbat-ui; do
    if compose_running "$svc"; then
      val_ok "Contenedor $svc"
    else
      val_fail "Contenedor $svc no está activo"
    fi
  done

  if compose_running "ollama"; then
    val_ok "Contenedor ollama"
  else
    val_warn "Contenedor ollama no activo (¿make dev sin perfil ollama?)"
  fi
}

check_data_stores() {
  section "Bases de datos"

  if $COMPOSE exec -T postgres pg_isready -U traddy -d traddy >/dev/null 2>&1; then
    val_ok "PostgreSQL responde"
  else
    val_fail "PostgreSQL no responde"
  fi

  if $COMPOSE exec -T redis redis-cli ping 2>/dev/null | grep -q PONG; then
    val_ok "Redis responde"
  else
    val_fail "Redis no responde"
  fi

  if $COMPOSE exec -T kafka /opt/kafka/bin/kafka-broker-api-versions.sh \
    --bootstrap-server localhost:9092 >/dev/null 2>&1; then
    val_ok "Kafka broker"
  else
    val_fail "Kafka broker no responde"
  fi
}

check_debezium() {
  section "Debezium CDC"
  if ! http_ok "http://localhost:8083/"; then
    val_fail "Debezium Connect (:8083)"
    return
  fi
  val_ok "Debezium Connect (:8083)"

  local status
  status=$(curl -sf --max-time 5 "http://localhost:8083/connectors/traddy-signals-connector/status" 2>/dev/null || true)
  if [[ -z "$status" ]]; then
    val_fail "Connector traddy-signals-connector no registrado — make register-connector"
    return
  fi

  if command -v jq >/dev/null 2>&1; then
    local state
    state=$(echo "$status" | jq -r '.connector.state // "UNKNOWN"')
    if [[ "$state" == "RUNNING" ]]; then
      val_ok "Connector traddy-signals-connector ($state)"
    else
      val_fail "Connector traddy-signals-connector ($state)"
    fi
  else
    val_ok "Connector traddy-signals-connector registrado"
  fi
}

check_ollama() {
  section "Ollama / LLM"
  if [[ "$MOCK_LLM" == "true" ]]; then
    val_warn "MOCK_LLM=true — LLM real desactivado"
    return
  fi

  if ! http_ok "http://localhost:11434/api/tags"; then
    val_fail "Ollama API (:11434)"
    return
  fi
  val_ok "Ollama API (:11434)"

  local tags
  tags=$(curl -sf --max-time 5 "http://localhost:11434/api/tags" 2>/dev/null || true)
  if echo "$tags" | grep -q "$MODEL"; then
    val_ok "Modelo ${MODEL} disponible"
  else
    val_fail "Modelo ${MODEL} no encontrado — espera el pull o ejecuta: make ollama-up"
  fi
}

check_app_daemons() {
  section "Servicios de aplicación"
  local daemons=(market-simulator signal-processor llm-analyst chart-api dashboard)
  for name in "${daemons[@]}"; do
    if daemon_alive "$name"; then
      val_ok "$name (proceso activo)"
    else
      val_fail "$name no está corriendo — ¿make dev?"
    fi
  done
}

check_http_endpoints() {
  section "HTTP / API"

  if http_ok "http://localhost:8080/health"; then
    val_ok "chart-api /health"
  else
    val_fail "chart-api /health (:8080)"
  fi

  if http_ok "http://localhost:3000"; then
    val_ok "Dashboard (:3000)"
  else
    val_fail "Dashboard (:3000)"
  fi

  if http_ok "http://localhost:8090/actuator/health"; then
    val_ok "Kafka UI (:8090)"
  else
    val_warn "Kafka UI (:8090) no responde"
  fi

  local crypto
  crypto=$(curl -sf --max-time 5 "http://localhost:8080/api/crypto" 2>/dev/null || true)
  if [[ -n "$crypto" ]] && echo "$crypto" | grep -q '"symbol"'; then
    val_ok "/api/crypto devuelve activos"
  else
    val_fail "/api/crypto sin datos — ejecuta: make fetch-crypto"
  fi

  local detail
  detail=$(curl -sf --max-time 5 "http://localhost:8080/api/crypto/${CRYPTO_SYMBOL}?range=1d" 2>/dev/null || true)
  if [[ -n "$detail" ]] && echo "$detail" | grep -q '"series"'; then
    val_ok "/api/crypto/${CRYPTO_SYMBOL} con serie histórica"
  else
    val_fail "/api/crypto/${CRYPTO_SYMBOL} sin serie"
  fi

  if http_ok "http://localhost:3000/api/crypto"; then
    val_ok "Proxy Vite /api → chart-api"
  else
    val_fail "Proxy Vite /api no funciona"
  fi
}

check_crypto_files() {
  section "Datos locales"
  if [[ "${SYMBOL}" != "${CRYPTO_SYMBOL}" ]]; then
    val_warn "SYMBOL=${SYMBOL} sin histórico — usa SYMBOL=BTC (make dev lo corrige)"
  fi
  if [[ -f "${ROOT}/data/crypto/${CRYPTO_SYMBOL}.json" ]]; then
    val_ok "data/crypto/${CRYPTO_SYMBOL}.json"
  else
    val_fail "Falta data/crypto/${CRYPTO_SYMBOL}.json"
  fi

  local count
  count=$(find "${ROOT}/data/crypto" -maxdepth 1 -name '*.json' 2>/dev/null | wc -l | tr -d ' ')
  if [[ "$count" -ge 5 ]]; then
    val_ok "Histórico crypto ($count activos)"
  else
    val_warn "Solo $count archivos crypto (se esperan 5)"
  fi
}

check_pipeline() {
  section "Pipeline en tiempo real"

  local candles signals price signal_key
  candles=$(pg_query "SELECT COUNT(*) FROM candles_1m WHERE symbol = '${SYMBOL}'" || echo "0")
  signals=$(pg_query "SELECT COUNT(*) FROM signals WHERE symbol = '${SYMBOL}'" || echo "0")
  price=$(redis_get "price:${SYMBOL}")
  signal_key=$(redis_get "signal:${SYMBOL}")

  if [[ "${candles:-0}" -gt 0 ]]; then
    val_ok "Velas 1m en PG (${candles} para ${SYMBOL})"
  else
    val_warn "Sin velas en PG — deja correr el simulador ≥1 minuto"
  fi

  if [[ "${signals:-0}" -gt 0 ]]; then
    val_ok "Señales en PG (${signals} para ${SYMBOL})"
  elif [[ "${candles:-0}" -gt 0 ]]; then
    val_fail "Hay velas pero 0 señales — reinicia: make dev-stop && make dev (revisa signal-processor.log)"
  else
    val_warn "Sin señales en PG — espera el cierre de la primera vela"
  fi

  if [[ -n "$price" && "$price" != "(nil)" ]]; then
    val_ok "Precio en Redis (${SYMBOL}=${price})"
  else
    val_warn "Sin precio en Redis — ¿market-simulator activo?"
  fi

  if [[ -n "$signal_key" && "$signal_key" != "(nil)" ]]; then
    val_ok "Última señal en Redis (${SYMBOL})"
  else
    val_warn "Sin señal en Redis aún"
  fi

  local brief
  brief=$(redis_get "brief:${SYMBOL}")
  if [[ -n "$brief" && "$brief" != "(nil)" ]]; then
    val_ok "Brief IA en Redis (${SYMBOL})"
  elif echo "$signal_key" | grep -qE '"type":"(BUY|SELL)"'; then
    val_warn "Hay BUY/SELL pero sin brief — revisa llm-analyst.log"
  else
    val_warn "Sin brief IA (normal hasta una señal BUY/SELL)"
  fi
}

main() {
  echo "Traddy Lab — validación"
  echo "Ejecuta tras: make dev"

  check_docker
  check_data_stores
  check_debezium
  check_ollama
  check_app_daemons
  check_http_endpoints
  check_crypto_files
  check_pipeline

  echo ""
  printf '\033[1mResumen\033[0m — %d ok, %d warn, %d fail\n' "$PASS" "$WARN" "$FAIL"

  if [[ "$FAIL" -gt 0 ]]; then
    echo ""
    dev_err "Validación fallida. Revisa lab/.dev/logs/ o ejecuta: make dev"
    exit 1
  fi

  if [[ "$WARN" -gt 0 ]]; then
    dev_warn "Validación OK con advertencias (el pipeline puede necesitar más tiempo)"
    exit 0
  fi

  dev_log "Todo correcto"
  exit 0
}

main "$@"
