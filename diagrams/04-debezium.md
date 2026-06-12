# Debezium — Change Data Capture (CDC)

Debezium observa cambios en PostgreSQL y los publica como eventos en Kafka. Analogía: **notario que avisa cada INSERT**.

```mermaid
sequenceDiagram
  participant Proc as signal-processor
  participant PG as PostgreSQL
  participant Deb as Debezium Connect
  participant K as Kafka
  participant LLM as llm-analyst

  Proc->>PG: INSERT INTO signals (...)
  Note over PG: WAL logical replication
  PG->>Deb: cambio en tabla signals
  Deb->>K: publica db.public.signals
  K->>LLM: consume evento CDC
  LLM->>LLM: extrae payload de la señal
```

```mermaid
flowchart LR
  PG[(PostgreSQL<br/>tabla signals)] -->|pgoutput slot| Deb[Debezium :8083]
  Deb -->|db.public.signals| Kafka[(Kafka)]
  Kafka --> LLM[llm-analyst]

  Reg[make register-connector] -->|signals-connector.json| Deb
```

**Connector:** `lab/infra/debezium/signals-connector.json`

- `plugin.name`: pgoutput
- `table.include.list`: public.signals
- `slot.name`: debezium_signals

**Por qué CDC y no solo Kafka?** El procesador ya publica en `market.signals`, pero CDC enseña el patrón real: reaccionar a cambios en la base de datos como fuente de verdad.
