# Go — Servicios backend

Cuatro microservicios Go + paquetes internos compartidos.

```mermaid
flowchart TB
  subgraph services [Servicios Go lab/services/]
    Sim[market-simulator]
    Proc[signal-processor]
    LLM[llm-analyst]
    API[chart-api]
  end

  subgraph internal [Paquetes internos]
    Agg[aggregator]
    Ind[indicators RSI SMA]
    Ana[analyst LLM client]
    Port[portfolio]
    Models[models]
  end

  Sim -->|publica ticks| Kafka[(Kafka)]
  Proc --> Agg & Ind
  Proc --> Kafka & Redis & PG
  LLM --> Ana
  LLM --> Kafka & PG & Redis
  API --> Port
  API --> Redis & PG & JSON[data/crypto/]
```

```mermaid
sequenceDiagram
  participant Sim as market-simulator
  participant Proc as signal-processor
  participant LLM as llm-analyst
  participant API as chart-api

  loop cada ~1s
    Sim->>Proc: tick via Kafka
  end
  Proc->>Proc: OHLCV 1m + RSI + SMA → señal
  Note over LLM: tras CDC de nueva señal
  LLM->>LLM: GenerateBrief()
  API->>API: REST /api/crypto, /api/brief, /api/signals
```

| Servicio | Responsabilidad |
|----------|-----------------|
| **market-simulator** | Random walk, publica `market.ticks` |
| **signal-processor** | Agrega velas, calcula indicadores, persiste y cachea |
| **llm-analyst** | Consume CDC, genera brief en español |
| **chart-api** | API HTTP para dashboard (cripto + pipeline) |

**Comandos:** `make run-simulator`, `make run-processor`, `make run-llm`, `make run-api`
