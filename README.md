# Traddy UTEL — Trading Inteligente

Repositorio del laboratorio hands-on del curso **Trading Inteligente: IA y Big Data para Invertir en Tiempo Real** (UTEL).

## Estructura

| Carpeta | Contenido |
|---------|-----------|
| [`lab/`](lab/) | Stack completo: Docker, servicios Go, dashboard Vite |
| [`docs/`](docs/) | Guías del curso, ejercicios, arquitectura y diagramas |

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

Detener todo:

```bash
make dev-stop
```

## Documentación

- [Guía del alumno](docs/guia-alumno.md)
- [Guía del instructor](docs/guia-instructor.md)
- [Ejercicios](docs/ejercicios.md)
- [Diagrama de la aplicación](docs/diagrama-aplicacion.md)
- [Detalle del laboratorio](lab/README.md)
