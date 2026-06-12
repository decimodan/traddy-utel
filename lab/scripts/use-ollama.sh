#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ENV_FILE="$ROOT/.env"
EXAMPLE="$ROOT/.env.example"

# shellcheck source=dev-lib.sh
source "$ROOT/scripts/dev-lib.sh"

if [[ ! -f "$ENV_FILE" ]]; then
  cp "$EXAMPLE" "$ENV_FILE"
fi

MODEL="${OLLAMA_MODEL:-$DEFAULT_OLLAMA_MODEL}"

set_env_var "$ENV_FILE" MOCK_LLM false
set_env_var "$ENV_FILE" OPENAI_API_KEY ollama
set_env_var "$ENV_FILE" OPENAI_BASE_URL http://localhost:11434/v1
set_env_var "$ENV_FILE" OPENAI_MODEL "$MODEL"

dev_log ".env configurado para Ollama local"
dev_log "  OPENAI_MODEL=${MODEL}"
dev_log ""
dev_log "Siguiente paso: make dev"
