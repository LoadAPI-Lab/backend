# LoadAPI backend

Load testing for HTTP APIs without writing scripts. A test is configured as data (endpoint, target RPS, duration,
ramp-up, or a sequence of steps), runs on a separate Go worker, and streams per-second metrics while it runs.

The load generator uses an **open workload model**: requests are sent on a schedule computed from the test start,
independently of how fast the target responds. Latency is measured twice — from the planned send time (response time)
and from the actual send time (service time) — and requests sent more than 10 ms late are counted separately instead of
being dropped. This avoids coordinated omission, where a slow target makes the generator send fewer requests and the
tail percentiles look better than they are.

## Features

- **Load tests** — one endpoint at a target RPS with linear ramp-up; real-time RPS, p50/p95/p99 response and service
  time, status codes, network error categories and late requests; summary saved to history.
- **Scenarios** — sequential steps with values extracted from JSON responses (`data.id` → `{{taskId}}`) and substituted
  into later steps; each step is `OK`, `FAILED` or `SKIPPED`; the variable chain is validated before the run.
- **Single requests** — send one request through the server and inspect status, headers, body and timing.
- **Data templating** — `{{$uuid}}`, `{{$randomInt}}`, `{{$randomEmail}}`, `{{$timestamp}}`, generated anew for every
  request.
- **OpenAPI import** — OpenAPI 3.0 / 3.1 files with endpoints and example bodies.
- **History** — cursor pagination, filters, re-run with the stored configuration, idempotent starts.
- **Security** — GitHub / Google OAuth, tokens in httpOnly cookies, SSRF protection on both the server and the worker,
  secrets masked in history.

## Architecture

```
Client ──REST / SSE──▶ Core (NestJS) ──▶ PostgreSQL
                           │   ▲
             test_jobs     │   │  test_results (started / finished)
                           ▼   │
                         RabbitMQ
                           │   ▲
                           ▼   │
                     Worker (Go) × N ──HTTP load──▶ target API
                           │
                           └── per-second snapshots, stop commands ──▶ Redis ──▶ Core ──SSE──▶ Client
```

- **Core** (`apps/core`) — control plane: REST API, auth, test lifecycle, history, scenarios, OpenAPI import, single
  requests, SSE metrics stream.
- **Worker** (`apps/worker`) — data plane: pulls one job at a time from RabbitMQ, generates load, publishes snapshots to
  Redis and lifecycle events to RabbitMQ. Add replicas to run more tests in parallel.
- **Test server** (`apps/testserver`) — a target with predictable behaviour for development, demos and benchmarks.

Queue and storage access is behind ports and adapters on both sides, so the transport can be replaced without changing
business logic.

## Quick start

Requires Docker with Compose. Run from the repository root:

```bash
cp infra/.env.example infra/.env
docker compose -f infra/docker-compose.yml up -d --build
```

| Service     | URL                        |
|-------------|----------------------------|
| API         | http://localhost:3001/v1   |
| Swagger     | http://localhost:3001/docs |
| Test server | http://localhost:8080      |
| RabbitMQ UI | http://localhost:15672     |

Sign-in requires a GitHub or Google OAuth app; setup, published images, scaling workers and the optional frontend
container are described in [infra/README.md](infra/README.md).

From inside the stack, use the test server as a target by its service name:
`http://testserver:8080/fixed?delay=10ms&size=1024`.

## Benchmarks

The worker was compared with k6 (`constant-arrival-rate`) and Vegeta against the test server, one generator at a time,
each pinned to one CPU core with the same memory limit. Full method, scripts and raw
results: [bench/README.md](bench/README.md).

At 1000 RPS (mean of 5 runs, target latency 10 ms):

|                             | Worker                | k6                    | Vegeta                |
|-----------------------------|-----------------------|-----------------------|-----------------------|
| Latency p50 / p95 / p99, ms | 10.36 / 10.89 / 11.11 | 10.68 / 11.22 / 11.40 | 10.46 / 10.87 / 11.19 |
| CPU per request, ms         | 0.087                 | 0.176                 | 0.101                 |
| Peak memory, MiB            | 7.7                   | 47.7                  | 18.4                  |

Highest rate that was held (at least 99 % of the target reached the server, no errors, no dropped iterations) with p99
at most twice its own value at 1000 RPS: worker and Vegeta 5000 RPS, k6 2000 RPS. At 6000 RPS the worker's p99 was 25.8
ms and Vegeta's 1182 ms. With a target that stalls for 5 s and only 50 executors, latency measured from the actual send
shows p99 = 11.5 ms (the stall disappears), while response time from the schedule shows 4.8 s.

All measurements were taken on a single machine; see the limitations in the benchmark README.

## Repository layout

```
apps/
  core/         NestJS control plane
  worker/       Go load generator
  testserver/   Go test target
bench/          benchmark stand, scripts, job examples, results
docs/           contracts between Core and the worker
infra/          Docker Compose files and environment
```

## Documentation

- [infra/README.md](infra/README.md) — running the stack, OAuth setup, images
- [apps/core/README.md](apps/core/README.md) — running Core outside Docker
- [apps/worker/README.md](apps/worker/README.md) — worker configuration and design
- [apps/testserver/README.md](apps/testserver/README.md) — test server endpoints
- [docs/contracts.md](docs/contracts.md) — job, snapshot, event and stop formats
- [bench/README.md](bench/README.md) — benchmarks

## Development

- Branches: `main` (releases), `dev` (integration), `feat/*` → pull request into `dev`.
- Commits follow Conventional Commits, checked by commitlint on commit.
- CI (GitHub Actions): formatting, lint, type check and tests for Core; `gofmt`, `go vet` and `go test -race` for the
  worker and the test server. Images for `core`, `worker` and `testserver` are published to GHCR on pushes to `dev` and
  `main`.

## License

[MIT](LICENSE)