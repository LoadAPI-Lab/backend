# Worker

Data plane of LoadAPI: a Go daemon that pulls one job at a time from RabbitMQ, runs it, publishes per-second snapshots to Redis and lifecycle events back to RabbitMQ. Several replicas read the same queue; each runs at most one test at a time, so measurements of one test are not affected by another.

## Run

In Docker it is part of the stack (see [infra/README.md](../../infra/README.md)). Outside Docker, with the infrastructure running:

```bash
cd apps/worker
cp .env.example .env
go run ./cmd/worker
```

Stop the `worker` container first, otherwise both consume the same queue.

## Configuration

Environment variables, read once at startup; an invalid value or an unreachable broker stops the worker.

| Variable | Default | Meaning |
|---|---|---|
| `MAX_WORKERS` | `10000` | upper bound of concurrent requests (executors) per test |
| `REQUEST_TIMEOUT` | `10s` | timeout of one request; must match `WORKER_REQUEST_TIMEOUT_MS` in Core |
| `REDIS_URL` | `redis://localhost:6379/0` | snapshots and stop commands |
| `RABBITMQ_URL` | `amqp://loadapi:loadapi@localhost:5672/` | jobs and events |
| `OUTBOUND_ALLOW_PRIVATE_NETWORKS` | `false` | allow targets in private and loopback ranges |
| `OUTBOUND_ALLOWED_HOSTS` | empty | comma-separated host names allowed regardless of their address |

`MAX_WORKERS` = 1000 RPS × 10 s timeout. Measured memory is about 9.5 MiB plus 55 KiB per in-flight request, so the worst case is about 545 MiB; give the container at least 600 MiB.

## How a load test runs

- **Scheduler** — computes the send time of request *i* from the test start (with linear ramp-up), so timing errors do not accumulate. It hands each send time to a free executor; if none is free, it starts a new one, up to `MAX_WORKERS`.
- **Executors** — goroutines that send requests over a shared keep-alive HTTP client and report the planned, sent and completed times. Response time is measured from the planned time, service time from the actual send; a request sent more than 10 ms late is counted as late.
- **Aggregator** — the only owner of the statistics: per-second snapshot and the whole-test summary. Percentiles use successful responses only (status < 400); errors are counted by status code and by network category (`timeout`, `connection_refused`, `connection_reset`, `dns`, `blocked`, `other`).

The roles communicate only through channels. After the planned duration no new requests are scheduled and requests in flight are drained up to the request timeout. A stop command cancels the test context; the partial result is still published. Idle connections are closed after each test.

Scenarios run steps sequentially with one HTTP client, extract values from JSON responses and substitute them into later steps. A step whose variables are missing is skipped without being sent. An optional `config.auth` (bearer, basic or API key) is added to every step unless the step sets that header or query parameter itself; while its variables are not extracted yet, steps are sent without it.

Outbound connections are checked after DNS resolution, so a host name that resolves to a private address is blocked as well.

## Layout

```
cmd/worker/          entry point, job loop, test lifecycle
internal/config/     environment configuration
internal/job/        job envelope and request description
internal/event/      started / finished events
internal/broker/     ports: Publisher, Consumer, StopWatcher
internal/adapter/    Redis, RabbitMQ and stdout adapters
internal/executor/   Executor interface, factory, load and scenario executors
internal/httpclient/ HTTP client with outbound address checks
internal/template/   placeholder resolver
internal/extractor/  value extraction from JSON responses
internal/metrics/    latency windows and percentiles
```

## Tests

```bash
cd apps/worker
gofmt -l .
go vet ./...
go test -race ./...
```