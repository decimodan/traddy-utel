# Apache Kafka — Bus de eventos

Kafka transporta mensajes entre servicios sin perderlos. Analogía: **tuberías de datos**.

```mermaid
flowchart LR
  subgraph producers [Productores]
    Sim[market-simulator]
    Proc[signal-processor]
    Deb[Debezium]
  end

  subgraph topics [Topics]
    T1[market.ticks]
    T2[market.candles.1m]
    T3[market.signals]
    T4[db.public.signals]
  end

  subgraph consumers [Consumidores]
    Proc2[signal-processor]
    LLM[llm-analyst]
    KUI[Kafbat UI]
  end

  Sim --> T1
  T1 --> Proc2
  Proc --> T2
  Proc --> T3
  Deb --> T4
  T4 --> LLM
  T3 -.->|fallback| LLM
  T1 & T2 & T3 & T4 --> KUI
```

| Topic | Formato | Quién escribe | Quién lee |
|-------|---------|---------------|-----------|
| `market.ticks` | Tick JSON | market-simulator | signal-processor |
| `market.candles.1m` | Candle OHLCV | signal-processor | debug / Kafbat |
| `market.signals` | Signal BUY/SELL/HOLD | signal-processor | llm-analyst (fallback) |
| `db.public.signals` | Envelope Debezium | Debezium | llm-analyst (principal) |

**Puerto:** 9092 · **Inspección:** http://localhost:8090 (Kafbat UI)
