# Traddy UTEL — Trading Inteligente

Laboratorio hands-on del curso **Trading Inteligente: IA y Big Data para Invertir en Tiempo Real** (UTEL).

Pipeline en tiempo real con **Kafka**, **Redis**, **PostgreSQL**, **Debezium**, servicios **Go**, un **LLM** que explica señales de mercado y un dashboard con **Lightweight Charts™**.

## Estructura

| Carpeta | Contenido |
|---------|-----------|
| [`lab/`](lab/) | Stack completo: Docker, servicios Go, dashboard Vite |
| [`diagrams/`](diagrams/) | Diagramas Mermaid de arquitectura y de cada tecnología |

## Quick start

```bash
git clone <url-del-repo>
cd traddy-utel/lab
make dev
```

Abrir http://localhost:3000

Comprobar salud del stack:

```bash
make validate
```

Detener servicios de aplicación:

```bash
make dev-stop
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

Diagramas detallados en [`diagrams/`](diagrams/):

- [Arquitectura general](diagrams/00-arquitectura-general.md)
- [Kafka](diagrams/01-kafka.md) · [Redis](diagrams/02-redis.md) · [PostgreSQL](diagrams/03-postgresql.md)
- [Debezium](diagrams/04-debezium.md) · [Go](diagrams/05-go-servicios.md) · [LLM/Ollama](diagrams/06-llm-ollama.md) · [Dashboard](diagrams/07-lightweight-charts.md)

## Documentación del lab

- [README del laboratorio](lab/README.md) — requisitos, variables de entorno, comandos Make y troubleshooting
- [Ejercicios](lab/README.md#ejercicios) — archivos con `TODO` para completar en el curso

## Requisitos

- Docker + Compose v2
- Go 1.22+
- Node.js 22+ (dashboard)
- 8 GB RAM recomendados

## Disclaimer

Contenido exclusivamente educativo. No constituye asesoramiento financiero.
