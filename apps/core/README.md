# Core

Control plane of LoadAPI: REST API, OAuth sign-in, test lifecycle, history, scenarios, OpenAPI import, single requests and the SSE metrics stream. NestJS on Fastify, PostgreSQL with Drizzle ORM, RabbitMQ, Redis.

## Run outside Docker

The infrastructure (PostgreSQL, Redis, RabbitMQ) still runs in Docker; stop the `core` container so the ports and the event queue are not shared. Requires Node.js 24 and pnpm 11.

```bash
docker compose -f infra/docker-compose.yml up -d postgres redis rabbitmq
docker compose -f infra/docker-compose.yml stop core

cd apps/core
cp .env.example .env
pnpm install
pnpm db:migrate
pnpm start:dev
```

Usernames and passwords in `apps/core/.env` must match `infra/.env`. OAuth keys and the frontend origin are configured as described in [infra/README.md](../../infra/README.md).

- API: http://localhost:3001/v1
- Swagger UI: http://localhost:3001/docs, OpenAPI JSON: http://localhost:3001/docs/json
- Health: http://localhost:3001/health

## Scripts

```bash
pnpm start:dev      # watch mode
pnpm build          # compile
pnpm start:prod     # run the compiled build
pnpm db:generate    # generate a migration from schema changes
pnpm db:migrate     # apply migrations
pnpm test           # unit tests (Vitest)
pnpm lint           # oxlint
pnpm format:check   # oxfmt
pnpm exec tsc --noEmit
```

Tests do not need a `.env` file.

## Structure

Each module (`auth`, `users`, `test-runs`, `api-specs`, `requests`, `scenarios`) has four layers:

| Layer            | Contents                                                                         |
| ---------------- | -------------------------------------------------------------------------------- |
| `domain`         | entities and rules, error codes, ports and repository interfaces, config schemas |
| `application`    | use cases, request and response DTOs, entity → response mappers                  |
| `infrastructure` | adapters: Drizzle repositories, RabbitMQ, Redis, OAuth strategies, JWT           |
| `presentation`   | controllers, guards, filters, queue consumers, schedulers                        |

Modules talk to each other only through exported use cases. `src/shared` holds rules used by several modules; `libs` holds reusable infrastructure (bootstrap, config, database, Redis, RabbitMQ, health).

## Test lifecycle

1. `POST /v1/test-runs` checks the optional `Idempotency-Key`, the concurrent test limit (`MAX_CONCURRENT_TESTS`, `503` when reached), stores the test as `PENDING` and publishes the job to `test_jobs`.
2. A worker publishes `started` (`RUNNING`) and `finished` (`COMPLETED`, `FAILED` or `STOPPED` with the result) to `test_results`. Core acknowledges an event only after it is written to the database; state changes are conditional updates, so a late event never overwrites a final state.
3. A watchdog marks tests as `FAILED` when no worker picks them up in time or the result does not arrive.
4. `GET /v1/test-runs/:id/metrics` streams the snapshot history from Redis, then live snapshots, then the final state.
5. `POST /v1/test-runs/:id/stop` sets a stop flag in Redis and publishes a stop command.

Message formats are in [docs/contracts.md](../../docs/contracts.md).
