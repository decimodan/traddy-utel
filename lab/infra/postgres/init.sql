-- Traddy lab schema

CREATE TABLE IF NOT EXISTS ticks (
  id BIGSERIAL PRIMARY KEY,
  symbol VARCHAR(16) NOT NULL,
  ts TIMESTAMPTZ NOT NULL,
  price NUMERIC(12, 4) NOT NULL,
  volume BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_ticks_symbol_ts ON ticks (symbol, ts DESC);

CREATE TABLE IF NOT EXISTS candles_1m (
  id BIGSERIAL PRIMARY KEY,
  symbol VARCHAR(16) NOT NULL,
  ts TIMESTAMPTZ NOT NULL,
  open NUMERIC(12, 4) NOT NULL,
  high NUMERIC(12, 4) NOT NULL,
  low NUMERIC(12, 4) NOT NULL,
  close NUMERIC(12, 4) NOT NULL,
  volume BIGINT NOT NULL DEFAULT 0,
  UNIQUE (symbol, ts)
);

CREATE INDEX IF NOT EXISTS idx_candles_symbol_ts ON candles_1m (symbol, ts DESC);

CREATE TABLE IF NOT EXISTS signals (
  id BIGSERIAL PRIMARY KEY,
  symbol VARCHAR(16) NOT NULL,
  ts TIMESTAMPTZ NOT NULL,
  type VARCHAR(8) NOT NULL CHECK (type IN ('BUY', 'SELL', 'HOLD')),
  rsi NUMERIC(6, 2),
  sma_fast NUMERIC(12, 4),
  sma_slow NUMERIC(12, 4),
  confidence NUMERIC(4, 2),
  price NUMERIC(12, 4)
);

CREATE INDEX IF NOT EXISTS idx_signals_symbol_ts ON signals (symbol, ts DESC);

CREATE TABLE IF NOT EXISTS ai_briefs (
  id BIGSERIAL PRIMARY KEY,
  symbol VARCHAR(16) NOT NULL,
  ts TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  signal_ref_id BIGINT REFERENCES signals (id),
  summary TEXT NOT NULL,
  disclaimer TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_briefs_symbol_ts ON ai_briefs (symbol, ts DESC);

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

-- Debezium publication (created by connector autocreate, but pre-create for clarity)
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_publication WHERE pubname = 'dbz_publication') THEN
    CREATE PUBLICATION dbz_publication FOR TABLE signals;
  END IF;
END $$;
