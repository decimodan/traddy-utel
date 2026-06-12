# LLM / Ollama — Capa de explicación (no ejecución)

El LLM **explica** señales cuantitativas; no ejecuta órdenes.

```mermaid
flowchart TB
  K[(Kafka db.public.signals)] --> LLM[llm-analyst]
  LLM --> Ana[analyst.go GenerateBrief]

  subgraph modes [Modos de operación]
    Mock[MOCK_LLM=true<br/>respuesta simulada]
    Ollama[Ollama local :11434<br/>llama3.2:1b]
    OpenAI[OpenAI API<br/>gpt-4o-mini]
  end

  Ana --> Mock
  Ana -->|OPENAI_BASE_URL localhost:11434| Ollama
  Ana -->|OPENAI_API_KEY real| OpenAI

  Ana --> PG[(ai_briefs)]
  Ana --> Redis[(brief:symbol)]
```

```mermaid
sequenceDiagram
  participant LLM as llm-analyst
  participant A as analyst.Analyst
  participant API as Ollama/OpenAI
  participant PG as PostgreSQL

  LLM->>A: SignalInput symbol type rsi price...
  alt MOCK_LLM=true
    A->>A: mockSummary()
  else LLM real
    A->>API: POST /v1/chat/completions
    API-->>A: summary text
  end
  A->>PG: INSERT ai_briefs
  A->>Redis: SET brief:{symbol}
```

**Variables:** `MOCK_LLM`, `OPENAI_API_KEY`, `OPENAI_BASE_URL`, `OPENAI_MODEL`

**Setup local:** `make use-ollama` + `make ollama-up`
