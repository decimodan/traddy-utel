#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

# shellcheck source=dev-lib.sh
source "$ROOT/scripts/dev-lib.sh"

ENV_FILE="$ROOT/.env"
if [[ -f "$ENV_FILE" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
fi

if ! docker info >/dev/null 2>&1; then
  dev_err "Docker no está disponible. Inicia Docker Desktop o Colima."
  exit 1
fi

ensure_ollama "$ROOT"
