#!/usr/bin/env bash
# Registra el connector Debezium con reintentos
set -euo pipefail

CONNECT_URL="${DEBEZIUM_URL:-http://localhost:8083}"
CONNECTOR_FILE="$(dirname "$0")/../infra/debezium/signals-connector.json"
MAX_RETRIES=30
SLEEP=2

echo "Esperando Debezium Connect en $CONNECT_URL ..."
for i in $(seq 1 $MAX_RETRIES); do
  if curl -sf "$CONNECT_URL/" > /dev/null 2>&1; then
    break
  fi
  if [ "$i" -eq "$MAX_RETRIES" ]; then
    echo "Debezium Connect no disponible"
    exit 1
  fi
  sleep $SLEEP
done

NAME=$(jq -r '.name' "$CONNECTOR_FILE")

if curl -sf "$CONNECT_URL/connectors/$NAME" > /dev/null 2>&1; then
  echo "Connector $NAME ya existe — actualizando config"
  curl -sf -X PUT "$CONNECT_URL/connectors/$NAME/config" \
    -H "Content-Type: application/json" \
    -d "$(jq '.config' "$CONNECTOR_FILE")" | jq .
else
  echo "Registrando connector $NAME"
  curl -sf -X POST "$CONNECT_URL/connectors" \
    -H "Content-Type: application/json" \
    -d @"$CONNECTOR_FILE" | jq .
fi

echo "Estado:"
curl -sf "$CONNECT_URL/connectors/$NAME/status" | jq . || curl -sf "$CONNECT_URL/connectors/$NAME/status" || true
