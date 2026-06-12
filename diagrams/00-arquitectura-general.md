# Arquitectura general — Traddy Lab

El lab combina **dos flujos** que convergen en el dashboard: histórico de cripto (Binance/JSON) y pipeline en tiempo real (Kafka).

```mermaid
flowchart TB
  subgraph historico [Flujo historico cripto]
    Binance[Binance API]
    Fetch[make fetch-crypto]
    JSON[data/crypto/*.json]
    Binance --> Fetch --> JSON
  end

  subgraph ingest [Ingesta tiempo real]
    Sim[market-simulator Go]
    Kafka[(Kafka :9092)]
    Sim -->|market.ticks| Kafka
  end

  subgraph process [Procesamiento]
    Proc[signal-processor Go]
    Redis[(Redis :6379)]
    PG[(PostgreSQL :5432)]
    Kafka --> Proc
    Proc -->|market.candles.1m market.signals| Kafka
    Proc --> Redis
    Proc --> PG
  end

  subgraph cdc [CDC]
    Deb[Debezium Connect :8083]
    PG -->|INSERT signals| Deb
    Deb -->|db.public.signals| Kafka
  end

  subgraph ia [IA generativa]
    LLM[llm-analyst Go]
    Ollama[Ollama / OpenAI]
    Kafka --> LLM
    LLM --> Ollama
    LLM --> PG
    LLM --> Redis
  end

  subgraph api [API y UI]
    API[chart-api Go :8080]
    UI[Dashboard Vite :3000]
    JSON --> API
    Redis --> API
    PG --> API
    API --> UI
  end

  subgraph obs [Observabilidad]
    KUI[Kafbat UI :8090]
    KUI --> Kafka
    KUI --> Deb
  end
```

## Flujo resumido

1. **Simulador** → ticks cada ~1 s → Kafka
2. **Procesador** → velas OHLCV + RSI/SMA + señales → PG, Redis, Kafka
3. **Debezium** → detecta nuevas señales en PG → evento CDC en Kafka
4. **LLM analyst** → genera brief educativo → PG + Redis
5. **chart-api** → sirve histórico cripto + señales/briefs → **Dashboard**
