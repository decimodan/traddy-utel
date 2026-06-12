# Traddy Lab — Trading Inteligente

Laboratorio hands-on del curso **Trading Inteligente: IA y Big Data para Invertir en Tiempo Real**.

## Quick start

```bash
cd lab
make dev
```

Un solo comando: crea `.env`, instala deps, descarga datos crypto si faltan, levanta Docker (Kafka, PG, Redis, Debezium, Ollama), compila servicios Go y abre el dashboard.

Abrir http://localhost:3000

La primera ejecución puede tardar (pull del modelo + histórico crypto). Las siguientes arrancan en ~1 minuto.

Comprobar que todo funciona tras el arranque:

```bash
make validate
```

**Kafka UI (Kafbat):** http://localhost:8090 — topics, mensajes, consumer groups y Debezium Connect.

Para detener servicios de aplicación (Docker sigue activo):

```bash
make dev-stop
make down              # opcional: para Kafka, Redis, PG, Debezium
```

### Arranque manual (terminales separadas)

```bash
make up
# Esperar ~30 segundos
make register-connector
make run-simulator
make run-processor
make run-llm
make run-api
make run-dashboard
```

## Arquitectura

```
market-simulator → Kafka (market.ticks)
                      ↓
              signal-processor → PG + Redis + Kafka (signals/candles)
                      ↓
              Debezium CDC → Kafka (db.public.signals)
                      ↓
              llm-analyst → PG (ai_briefs) + Redis
                      ↓
              chart-api → dashboard (Lightweight Charts)
```

Diagramas de arquitectura en [`../diagrams/`](../diagrams/). Vista general: [`../diagrams/00-arquitectura-general.md`](../diagrams/00-arquitectura-general.md).

## Requisitos

- Docker + Compose v2
- Go 1.22+
- Node.js 22+ (dashboard)
- 8 GB RAM recomendados

## Variables de entorno

Ver [`.env.example`](./.env.example).

| Variable | Descripción |
|----------|-------------|
| `MOCK_LLM` | `true` = respuestas simuladas; `false` = Ollama local (default) |
| `OPENAI_API_KEY` | `ollama` en local, o API key de OpenAI |
| `OPENAI_BASE_URL` | `http://localhost:11434/v1` (Ollama) u OpenAI |
| `OPENAI_MODEL` | `llama3.2:1b` (local, ~1 GB RAM) o `gpt-4o-mini` (OpenAI) |
| `SYMBOL` | Símbolo del simulador en tiempo real (default: `BTC`) |

Modelos Ollama y RAM aproximada: `llama3.2:1b` (~1 GB), `llama3.2:3b` (~2 GB), `llama3` (~8 GB). Con Docker + lab completo, usa **1b** salvo que tengas 16 GB+ libres.

## Comandos Make

| Comando | Descripción |
|---------|-------------|
| `make fetch-crypto` | Descarga histórico 5 años (Binance → `data/crypto/`) |
| `make dev` | Todo en uno: deps, datos, infra, Ollama, servicios, dashboard |
| `make validate` | Comprueba infra, servicios, API, datos y pipeline |
| `make ollama-up` | Solo Ollama en Docker y pull del modelo |
| `make use-ollama` | Reconfigura `.env` para Ollama local |
| `make dev-stop` | Detiene servicios Go y dashboard |
| `make up` | Levanta Kafka, Redis, PostgreSQL, Debezium, Kafbat UI |
| `make down` | Para infraestructura |
| `make register-connector` | Registra connector Debezium |
| `make seed` | Publica ticks desde CSV (fallback offline) |
| `make test` | Tests unitarios (indicadores) |
| `make run-*` | Ejecuta cada servicio Go / dashboard |

## Ejercicios

Los alumnos completan `TODO` marcados en:

- `services/market-simulator/main.go` — Ejercicio 1
- `services/internal/aggregator/aggregator.go` — Ejercicio 2
- `services/internal/indicators/indicators.go` — Ejercicio 2
- `services/internal/analyst/analyst.go` — Ejercicio 4
- `web/dashboard/src/chart.ts` — Ejercicio 5
- `web/dashboard/src/main.ts` — Ejercicio 6

Los enunciados detallados se entregan en el curso; los puntos de entrada son los archivos listados arriba.

## Troubleshooting

**Debezium connector FAILED:** espera a que PostgreSQL esté listo; `make register-connector`.

**No hay velas:** el processor agrupa por minuto; deja correr el simulador ≥1 minuto.

**Dashboard vacío:** verifica `make run-api` y que hay datos en PG.

**LLM sin API key:** usa `MOCK_LLM=true` en `.env`.

**Ollama `insufficient memory`:** el modelo es demasiado grande. En `.env` pon `OPENAI_MODEL=llama3.2:1b`, luego `make dev-stop && make dev`. O usa `MOCK_LLM=true` sin Ollama.

**`make dev` falla o puerto en uso:** ejecuta `make dev-stop` y luego `make dev`. Si Docker no responde: `colima start`. Logs en `lab/.dev/logs/`.

## Disclaimer

Contenido exclusivamente educativo. No constituye asesoramiento financiero.
