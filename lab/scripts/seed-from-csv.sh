#!/usr/bin/env bash
# Publica ticks desde CSV a Kafka (fallback offline)
set -euo pipefail

CSV="${1:-$(dirname "$0")/../data/sample_ticks.csv}"
BROKERS="${KAFKA_BROKERS:-localhost:9092}"
TOPIC="market.ticks"
INTERVAL="${SEED_INTERVAL_MS:-500}"

if [ ! -f "$CSV" ]; then
  echo "CSV no encontrado: $CSV"
  exit 1
fi

echo "Publicando ticks desde $CSV a $TOPIC (intervalo ${INTERVAL}ms)"

tail -n +2 "$CSV" | while IFS=, read -r symbol ts price volume; do
  payload=$(jq -nc --arg s "$symbol" --arg t "$ts" --argjson p "$price" --argjson v "$volume" \
    '{symbol:$s, ts:$t, price:$p, volume:$v}')
  echo "$payload" | docker compose exec -T kafka /opt/kafka/bin/kafka-console-producer.sh \
    --bootstrap-server localhost:9092 \
    --topic "$TOPIC" \
    --property "parse.key=false" 2>/dev/null || \
  echo "$payload" | kafka-console-producer --broker-list "$BROKERS" --topic "$TOPIC" 2>/dev/null || true
  sleep 0.5
done

echo "Seed completado"
