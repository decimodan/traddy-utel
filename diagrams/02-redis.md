# Redis — Cache de estado caliente

Redis guarda el **último valor** de cada entidad para lecturas rápidas. Analogía: **memoria a corto plazo**.

```mermaid
flowchart TB
  Proc[signal-processor] -->|escribe| R[(Redis :6379)]
  LLM[llm-analyst] -->|escribe| R
  API[chart-api] -->|lee primero| R
  API -->|fallback| PG[(PostgreSQL)]

  subgraph keys [Claves]
    K1["price:{symbol}"]
    K2["candle:{symbol}:latest"]
    K3["signal:{symbol}"]
    K4["brief:{symbol}"]
  end

  R --- K1 & K2 & K3 & K4
```

| Clave | Escrita por | TTL | Contenido |
|-------|-------------|-----|-----------|
| `price:{symbol}` | signal-processor | 60s | Último precio (string) |
| `candle:{symbol}:latest` | signal-processor | 120s | JSON última vela |
| `signal:{symbol}` | signal-processor | 300s | JSON última señal |
| `brief:{symbol}` | llm-analyst | 600s | JSON último brief IA |

**Uso en la app:** `chart-api` consulta Redis para datos en tiempo real antes de ir a PostgreSQL.
