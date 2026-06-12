#!/usr/bin/env bash
set -euo pipefail

COMPOSE="docker compose"
if ! docker compose version >/dev/null 2>&1; then
  COMPOSE="docker-compose"
fi

$COMPOSE exec -T postgres psql -U traddy -d traddy <<'SQL'
CREATE TABLE IF NOT EXISTS portfolio_state (
  symbol VARCHAR(16) PRIMARY KEY,
  cash NUMERIC(12, 4) NOT NULL,
  shares NUMERIC(16, 8) NOT NULL DEFAULT 0,
  initial_cash NUMERIC(12, 4) NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS portfolio_trades (
  id BIGSERIAL PRIMARY KEY,
  symbol VARCHAR(16) NOT NULL,
  signal_id BIGINT REFERENCES signals (id),
  ts TIMESTAMPTZ NOT NULL,
  side VARCHAR(4) NOT NULL CHECK (side IN ('BUY', 'SELL')),
  signal_type VARCHAR(8) NOT NULL,
  price NUMERIC(12, 4) NOT NULL,
  shares NUMERIC(16, 8) NOT NULL,
  amount NUMERIC(12, 4) NOT NULL,
  cash_after NUMERIC(12, 4) NOT NULL,
  shares_after NUMERIC(16, 8) NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_portfolio_trades_symbol_ts ON portfolio_trades (symbol, ts DESC);
SQL
