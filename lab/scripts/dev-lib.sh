#!/usr/bin/env bash
# Funciones compartidas para dev.sh y dev-stop.sh

dev_log() { printf '\033[1;34m[dev]\033[0m %s\n' "$*"; }
dev_warn() { printf '\033[1;33m[dev]\033[0m %s\n' "$*"; }
dev_err() { printf '\033[1;31m[dev]\033[0m %s\n' "$*" >&2; }

# Modelo Ollama por defecto (~1 GB RAM). llama3 (8B) requiere ~8 GB y falla en muchos equipos.
DEFAULT_OLLAMA_MODEL="${DEFAULT_OLLAMA_MODEL:-llama3.2:1b}"

set_env_var() {
  local env_file="$1"
  local key="$2"
  local value="$3"
  if grep -q "^${key}=" "$env_file" 2>/dev/null; then
    if [[ "$(uname -s)" == "Darwin" ]]; then
      sed -i '' "s|^${key}=.*|${key}=${value}|" "$env_file"
    else
      sed -i "s|^${key}=.*|${key}=${value}|" "$env_file"
    fi
  else
    echo "${key}=${value}" >> "$env_file"
  fi
}

ensure_llm_model() {
  local root="$1"
  local env_file="${root}/.env"
  [[ -f "$env_file" ]] || return 0
  if grep -qE '^OPENAI_MODEL=(llama3|llama3:latest)$' "$env_file" 2>/dev/null; then
    dev_warn "OPENAI_MODEL=llama3 requiere ~8 GB RAM — cambiando a ${DEFAULT_OLLAMA_MODEL}"
    set_env_var "$env_file" OPENAI_MODEL "$DEFAULT_OLLAMA_MODEL"
  fi
}

free_port() {
  local port="$1"
  local pids
  pids=$(lsof -ti:"$port" 2>/dev/null || true)
  if [[ -n "$pids" ]]; then
    dev_warn "Liberando puerto $port"
    echo "$pids" | xargs kill -TERM 2>/dev/null || true
    sleep 1
    echo "$pids" | xargs kill -9 2>/dev/null || true
  fi
}

stop_app_services() {
  local root="${1:-}"
  local pid_file="${root}/.dev/pids"
  local bin_dir="${root}/.dev/bin"

  if [[ -f "$pid_file" ]]; then
    while read -r _name pid; do
      [[ -z "${pid:-}" ]] && continue
      kill -TERM "$pid" 2>/dev/null || true
      pkill -P "$pid" 2>/dev/null || true
    done < "$pid_file"
    rm -f "$pid_file"
  fi

  # Matar binarios y procesos huérfanos
  if [[ -d "$bin_dir" ]]; then
    for bin in "$bin_dir"/*; do
      [[ -x "$bin" ]] && pkill -f "$bin" 2>/dev/null || true
    done
  fi
  for svc in market-simulator signal-processor llm-analyst chart-api; do
    pkill -f "services/${svc}" 2>/dev/null || true
    pkill -f "/${svc}$" 2>/dev/null || true
  done
  pkill -f "vite.*dashboard" 2>/dev/null || true

  free_port 3000
  free_port 8080
  sleep 1
}

# Inicia proceso en nueva sesión (sobrevive al cierre de make dev en macOS)
start_daemon() {
  local name="$1"
  local logfile="$2"
  local pid_file="$3"
  shift 3

  dev_log "Iniciando $name..."
  : >>"$logfile"

  local pid
  pid=$(python3 - "$logfile" "$@" <<'PY'
import subprocess, sys
log_path = sys.argv[1]
cmd = sys.argv[2:]
with open(log_path, "a") as log:
    p = subprocess.Popen(
        cmd,
        stdout=log,
        stderr=subprocess.STDOUT,
        stdin=subprocess.DEVNULL,
        start_new_session=True,
    )
    print(p.pid)
PY
)
  echo "$name $pid" >> "$pid_file"
}

build_go_services() {
  local root="$1"
  local bin_dir="${root}/.dev/bin"
  mkdir -p "$bin_dir"

  dev_log "Compilando servicios Go..."
  (cd "${root}/services/market-simulator" && go build -o "${bin_dir}/market-simulator" .)
  (cd "${root}/services/signal-processor" && go build -o "${bin_dir}/signal-processor" .)
  (cd "${root}/services/llm-analyst" && go build -o "${bin_dir}/llm-analyst" .)
  (cd "${root}/services/chart-api" && go build -o "${bin_dir}/chart-api" .)
}

set_env_var() {
  local env_file="$1"
  local key="$2"
  local value="$3"
  if grep -q "^${key}=" "$env_file" 2>/dev/null; then
    if [[ "$(uname -s)" == "Darwin" ]]; then
      sed -i '' "s|^${key}=.*|${key}=${value}|" "$env_file"
    else
      sed -i "s|^${key}=.*|${key}=${value}|" "$env_file"
    fi
  else
    echo "${key}=${value}" >> "$env_file"
  fi
}

ensure_symbol() {
  local root="$1"
  local env_file="$root/.env"
  local sym="${SYMBOL:-BTC}"
  if [[ -f "${root}/data/crypto/${sym}.json" ]]; then
    return 0
  fi
  dev_warn "SYMBOL=${sym} sin histórico crypto — actualizando a BTC"
  set_env_var "$env_file" SYMBOL BTC
  SYMBOL=BTC
  export SYMBOL
}

ensure_kafka_topics() {
  local root="$1"
  local compose
  compose="$(compose_cmd)"
  local topics=(market.ticks market.candles.1m market.signals)
  dev_log "Verificando topics Kafka..."
  for topic in "${topics[@]}"; do
    (cd "$root" && $compose exec -T kafka /opt/kafka/bin/kafka-topics.sh \
      --create --if-not-exists \
      --bootstrap-server localhost:9092 \
      --topic "$topic" \
      --partitions 1 \
      --replication-factor 1) >/dev/null 2>&1 || true
  done
}

compose_cmd() {
  if docker compose version >/dev/null 2>&1; then
    echo "docker compose"
  else
    echo "docker-compose"
  fi
}

ensure_deps() {
  local root="${1:-}"

  if [[ ! -d "${root}/web/dashboard/node_modules" ]]; then
    dev_log "Instalando dependencias npm (dashboard)..."
    (cd "${root}/web/dashboard" && npm install)
  fi

  dev_log "Verificando módulos Go..."
  (cd "${root}/services" && go mod tidy)
}

ensure_crypto_data() {
  local root="${1:-}"
  local data_dir="${root}/data/crypto"

  if [[ -f "${data_dir}/BTC.json" ]]; then
    return 0
  fi

  dev_log "Descargando histórico crypto (5 años, Binance)..."
  (cd "${root}/tools/fetch-crypto" && go run . -out ../../data/crypto -years 5)
}

ollama_up() {
  local root="$1"
  local compose="$2"
  (cd "$root" && $compose --profile ollama up -d ollama)
}

ensure_ollama() {
  local root="${1:-}"
  local model="${OPENAI_MODEL:-${OLLAMA_MODEL:-$DEFAULT_OLLAMA_MODEL}}"
  local compose
  compose="$(compose_cmd)"

  dev_log "Levantando Ollama..."
  if ! ollama_up "$root" "$compose"; then
    dev_warn "Ollama no arrancó (red Docker obsoleta tras reinicio de Colima) — recreando contenedor..."
    docker rm -f lab-ollama-1 2>/dev/null || true
    if ! ollama_up "$root" "$compose"; then
      dev_warn "No se pudo levantar Ollama — revisa: $compose --profile ollama logs ollama"
      return 1
    fi
  fi

  dev_log "Esperando Ollama en :11434..."
  for _ in $(seq 1 30); do
    if curl -sf http://localhost:11434/api/tags >/dev/null 2>&1; then
      break
    fi
    if ! docker ps --format '{{.Names}}' 2>/dev/null | grep -qx 'lab-ollama-1'; then
      dev_warn "Contenedor Ollama no está corriendo — recreando..."
      docker rm -f lab-ollama-1 2>/dev/null || true
      ollama_up "$root" "$compose" || true
    fi
    sleep 2
  done

  if ! curl -sf http://localhost:11434/api/tags >/dev/null 2>&1; then
    dev_warn "Ollama no respondió — ejecuta: $compose --profile ollama logs ollama"
    return 1
  fi

  if (cd "$root" && $compose --profile ollama exec -T ollama ollama list 2>/dev/null) | grep -Fq "${model}"; then
    dev_log "Modelo ${model} ya disponible"
    return 0
  fi

  dev_log "Descargando ${model} (~1 GB RAM para 1b, ~8 GB para llama3)..."
  if ! (cd "$root" && $compose --profile ollama exec -T ollama ollama pull "$model"); then
    dev_warn "No se pudo descargar ${model}."
    dev_warn "Si ves 'insufficient memory', usa OPENAI_MODEL=${DEFAULT_OLLAMA_MODEL} o MOCK_LLM=true"
    return 1
  fi
  dev_log "Ollama listo — ${model} en http://localhost:11434/v1"
}
