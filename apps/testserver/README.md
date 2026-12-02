# Test server

An HTTP target with predictable behaviour for development, demos and benchmarks. Go standard library only, in-memory storage, no database: response time depends only on the request parameters, so differences between load generators are differences of the generators.

Listens on `:8080`. In the Docker stack it is reachable as `http://testserver:8080` from Core and the worker and as `http://localhost:8080` from the host.

## Endpoints

| Endpoint | Behaviour |
|---|---|
| `GET /fixed?delay=10ms&size=1024` | responds after exactly `delay` with a body of `size` bytes; the main benchmark target |
| `GET /status/{code}` | responds immediately with the given status code |
| `GET /flaky?errorRate=0.2` | responds with an error for the given share of requests, after the same delay as successful ones |
| `POST /auth/login` | `{"email","password"}` → `{"accessToken","tokenType"}`; `401` only for an empty email or password |
| `POST /tasks` | creates a task (`Authorization: Bearer <token>`), responds `{"data": {"id", "title", "status", "createdAt"}}` |
| `GET` / `PATCH` / `DELETE /tasks/{id}` | read, update and delete the owner's task |
| `POST /users` | `{"email","name"}`; `409` when the email already exists, for templating demos |
| `GET /admin/stats` | requests received per second, for checking generators from the server side |
| `POST /admin/reset` | resets the counters |
| `GET /openapi.yaml` | OpenAPI specification of this server |

`delay` needs a unit (`10ms`, `2s`), otherwise the response is `400`.

## Stalls

With `STALL_EVERY` and `STALL_FOR` set (for example `30s` and `5s`), the server stops responding for `STALL_FOR` every `STALL_EVERY`. Used to show coordinated omission. Both must be set together, and `STALL_FOR` must be shorter than `STALL_EVERY`.

## Run and test

```bash
cd apps/testserver
go run .
go test -race ./...
```