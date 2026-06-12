#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=dev-lib.sh
source "$ROOT/scripts/dev-lib.sh"

stop_app_services "$ROOT"
dev_log "Servicios de aplicación detenidos. Infra Docker sigue activa (make down para pararla)."
