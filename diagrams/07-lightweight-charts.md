# Lightweight Charts + Vite — Dashboard

Frontend en `lab/web/dashboard/`: TypeScript, Vite y gráficos TradingView Lightweight Charts™.

```mermaid
flowchart TB
  subgraph browser [http://localhost:3000]
    Main[main.ts]
    APIclient[api.ts]
    Chart[chart.ts Lightweight Charts]
    Styles[styles.css]
    Main --> APIclient & Chart
  end

  subgraph backend [chart-api :8080]
    E1[GET /api/crypto]
    E2[GET /api/crypto/:symbol?range=]
    E3[GET /api/brief/:symbol]
    E4[GET /api/signals/:symbol]
  end

  APIclient --> E1 & E2 & E3 & E4
  E2 --> Binance[Binance live 1d]
  E2 --> JSON[data/crypto/*.json 1w-5y]
  E3 & E4 --> Redis & PG
  Chart -->|area series OHLCV| E2
```

```mermaid
flowchart LR
  subgraph ui [Componentes UI]
    Sidebar[Lista cripto BTC ETH SOL...]
    Header[Precio par exchange]
    RangeBar[Rangos 1d 1w 1m 6m YTD 1y 5y]
    AreaChart[Gráfico area]
    AIPanel[Panel Análisis IA poll 15s]
  end

  Sidebar -->|click símbolo| Header
  Header --> AreaChart & RangeBar & AIPanel
```

| Parte UI | Endpoint | Fuente |
|----------|----------|--------|
| Sidebar | `/api/crypto` | JSON local + Binance |
| Gráfico | `/api/crypto/:symbol?range=` | Binance o JSON |
| Panel IA | `/api/brief`, `/api/signals` | Redis/PG (pipeline) |

**Comando:** `make run-dashboard` (Vite dev server puerto 3000)
