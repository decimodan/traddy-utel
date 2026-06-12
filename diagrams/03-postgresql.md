# PostgreSQL — Persistencia permanente

PostgreSQL es el **archivo histórico** del lab. Analogía: **libro contable permanente**.

```mermaid
erDiagram
  ticks ||--o{ candles_1m : agrega
  candles_1m ||--o{ signals : genera
  signals ||--o| ai_briefs : explica

  ticks {
    bigint id PK
    varchar symbol
    timestamptz ts
    numeric price
    bigint volume
  }
  candles_1m {
    bigint id PK
    varchar symbol
    timestamptz ts
    numeric open high low close
    bigint volume
  }
  signals {
    bigint id PK
    varchar symbol
    timestamptz ts
    varchar type
    numeric rsi sma_fast sma_slow confidence price
  }
  ai_briefs {
    bigint id PK
    bigint signal_ref_id FK
    text summary disclaimer
  }
```

```mermaid
flowchart LR
  Proc[signal-processor] -->|INSERT| candles_1m & signals
  LLM[llm-analyst] -->|INSERT| ai_briefs
  Deb[Debezium] -->|lee WAL| signals
  API[chart-api] -->|SELECT historial| candles_1m & signals & ai_briefs
```

**Config clave:** `wal_level=logical` (requerido para Debezium CDC).

**Puerto:** 5432 · **Base:** `traddy`
