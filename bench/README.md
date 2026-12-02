# Benchmarks

Run test jobs against the local stack and read the results.

Start the stack first: see [infra/README.md](../infra/README.md).

## Results

Summaries of the recorded runs are in `bench/results/<experiment>/summary.md` (and `summary.csv`), raw results next to
them.

| Experiment | Question                                                                                                         | Result                                                                                                                                                                                                                                        |
|------------|------------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| e1         | Same rate (1000 RPS, 5 runs): do the generators measure the same latency, at what cost?                          | p99 11.11 / 11.40 / 11.19 ms (worker / k6 / Vegeta); CPU per request 0.087 / 0.176 / 0.101 ms; peak memory 7.7 / 47.7 / 18.4 MiB                                                                                                              |
| e2         | Rate from 1000 to 8000 RPS: up to what rate does each generator hold the target?                                 | without errors and dropped iterations: worker and Vegeta up to 8000, k6 up to 2000; additionally with p99 at most twice its 1000 RPS value: worker and Vegeta 5000, k6 2000; at 6000 RPS p99 is 25.8 ms for the worker and 1182 ms for Vegeta |
| e3         | Target stalls 5 s every 30 s at 1000 RPS: what do the two latencies show with enough and with too few executors? | 10 000 executors: response and service time p99 ≈ 4.8 s, the target keeps receiving ≥ 985 requests per second; 50 executors: response time p99 4.8 s, service time p99 11.5 ms, 11 609 late requests                                          |
| e4         | 1, 2, 3 workers at 1000 RPS each on one machine                                                                  | 1000 / 2000 / 3000 RPS at the target, no errors, p99 11.1–11.3 ms                                                                                                                                                                             |

Limitations: one machine with the generator pinned to one core, tools with default settings (k6 starts with 100
pre-allocated VUs), e2 and e4 have one run per configuration. The second e2 criterion was added after the runs.

Run all commands from the repository root. Requires `python3`.

## Run a test

```bash
bench/scripts/publish-job.sh bench/jobs/scenario-demo.json
bench/scripts/publish-job.sh bench/jobs/single-fixed.json
bench/scripts/publish-job.sh bench/jobs/single-users.json
```

## Read results

```bash
bench/scripts/read-results.sh                                    # all events
bench/scripts/read-results.sh | tail -1 | python3 -m json.tool   # last result
bench/scripts/read-results.sh --consume                          # read and clear the queue
```

## Watch live snapshots

```bash
docker compose -f infra/docker-compose.yml exec redis redis-cli PSUBSCRIBE 'snapshot:*'
```

## Record CPU and memory

```bash
bench/scripts/record-stats.sh bench/results/run.csv   # Ctrl+C to stop
```

## Benchmark stand

Compares the worker with k6 and Vegeta under identical CPU and memory limits. `infra/docker-compose.bench.yml` is used
only for measurements, always together with the main file. The `bench` profile adds the idle `k6` and `vegeta`
containers; runs are started in them with `docker compose exec`.

```bash
alias dcb='docker compose -f infra/docker-compose.yml -f infra/docker-compose.bench.yml --profile bench'
dcb up -d --build redis rabbitmq testserver worker k6 vegeta
```

Core must be stopped during measurements, otherwise it consumes `test_results` and the scripts cannot read the worker
results:

```bash
dcb stop core
```

Check the applied limits:

```bash
docker inspect -f '{{.Name}} cpuset={{.HostConfig.CpusetCpus}} mem={{.HostConfig.Memory}} swap={{.HostConfig.MemorySwap}}' \
  $(dcb ps -q worker k6 vegeta testserver)
```

| Variable                 | Default   | Applies to                                  |
|--------------------------|-----------|---------------------------------------------|
| `BENCH_GENERATOR_CPUS`   | `2`       | worker, k6, vegeta                          |
| `BENCH_GENERATOR_MEM`    | `1g`      | worker, k6, vegeta (memory and memory+swap) |
| `BENCH_GOMEMLIMIT`       | `900MiB`  | worker, k6, vegeta                          |
| `BENCH_TARGET_CPUS`      | `4-7`     | testserver                                  |
| `BENCH_INFRA_CPUS`       | `0-1`     | redis, rabbitmq, postgres, core             |
| `MAX_WORKERS`            | `10000`   | worker                                      |
| `BENCH_UID`, `BENCH_GID` | `1000`    | k6, vegeta user, must own `bench/results`   |
| `K6_VERSION`             | `2.3.0`   | k6 image                                    |
| `VEGETA_VERSION`         | `12.13.0` | vegeta image                                |

The CPU defaults fit a 4-core / 8-thread CPU with SMT pairs 0-1, 2-3, 4-5, 6-7: infrastructure on core 0, the generator
alone on core 1 (CPU 3 stays idle), the test server on cores 2-3. Check the layout with `lscpu -e=CPU,CORE`.

## Single benchmark run

`bench/scripts/run.sh` runs one generator once against the test server and writes a normalized result. Bring the stand
up as above and stop Core first.

```bash
bench/scripts/run.sh --generator worker|k6|vegeta --rate N --duration SECONDS --out NAME [--url URL] [--max-workers N]
bench/scripts/run.sh --generator k6 --rate 200 --duration 10 --out e1/k6-1
```

- `--url` defaults to `http://testserver:8080/fixed?delay=10ms&size=1024`.
- `--max-workers` applies to the worker only (default `10000`); k6 `MAX_VUS` and Vegeta `-max-workers` are always
  `10000`.
- The generator container is recreated before every run, so `memoryPeakMiB` and CPU usage cover only this run. They are
  read from the container cgroup (cgroup v2 with `memory.peak` is required).
- The result is `bench/results/NAME.json`; the raw generator report is saved next to it as `NAME.<generator>.json`
  (Vegeta also keeps the git-ignored `NAME.bin`).
- `latencyMs` is measured from the actual send: worker `serviceTime`, k6 `http_req_duration{expected_response:true}`,
  Vegeta `latencies`. The worker result also has `responseTimeMs` (from the planned send) and `lateCount`; k6 adds
  `droppedIterations`.
- `cpu.attackSeconds` and `cpu.attackMsPerRequest` cover load generation only; `cpu.usageSeconds` and `cpu.msPerRequest`
  cover the whole run. They differ only for Vegeta, whose `vegeta report` runs after the attack; the worker and k6
  aggregate inside the same process, so both pairs are equal for them.
- `server` holds the test server counters (`totalRequests`, `perSecond`) for cross-checking the generator counts, and
  `cpuUsageSeconds`, the test server container CPU from just before the load to its end (to the end of the attack for
  Vegeta).
- `status` is `COMPLETED`, or `STOPPED` for a worker run stopped on overrun (see below); k6 and Vegeta runs are always
  `COMPLETED`. `elapsedSeconds` is `finishedAt − startedAt` (for the worker, the times from its `finished` event).
- `actualRps` is `requests.total / durationSeconds` and does not show requests sent after the planned end.
  `server.windowRps` is the mean of `server.perSecond` over the inner seconds 1..duration−1 (seconds the server did not
  reach count as zero): the requests that actually reached the server during the planned test time. Seconds 0 and the
  last one are partial because the reset happens just before the load.
- Overrun (worker): if no `finished` event arrives within duration + 60 s, `run.sh` stops the test the way Core does
  (`SET stopped:<testId> 1 EX 86400`, then `PUBLISH stop:<testId> ""`) and waits up to 30 s more. A `STOPPED` event with
  the partial result is saved and normalized like `COMPLETED`. If it still does not arrive, the worker container is
  recreated to kill the load and the run fails. On any other failure or Ctrl+C during the load the generator container
  is recreated too, so no load from the run continues after `run.sh` returns.
- For the worker, the per-second snapshots from Redis (`snapshot-history:<testId>`) are saved as `NAME.snapshots.jsonl`,
  one JSON per line. An empty list only prints a warning.

## Experiments

`bench/scripts/experiment.sh` runs one experiment of the methodology through `run.sh` and writes the results to
`bench/results/<experiment>/`. It checks that Core is stopped and exactly one worker is running, prints the plan (runs
and approximate time), then runs with a 5 s pause between runs. A failed run is reported and the rest continue; the
script exits non-zero at the end if any run failed.

```bash
bench/scripts/experiment.sh e1
bench/scripts/experiment.sh e2 [--rates "5000 6000"]
bench/scripts/experiment.sh e3
```

| Experiment | Runs                                                                                                                                                                                | Output                       |
|------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|------------------------------|
| `e1`       | rate 1000, 60 s, 5 repeats of worker, k6, vegeta; the order rotates every repeat (worker k6 vegeta, k6 vegeta worker, vegeta worker k6, ...)                                        | `e1/<generator>-<repeat>`    |
| `e2`       | 60 s, one run per generator for each rate 1000 2000 3000 4000 5000 6000 7000 8000; `--rates` replaces the steps, e.g. to refine between the last passing and the first failing step | `e2/<generator>-<rate>`      |
| `e3`       | worker only, rate 1000, 60 s, 5 repeats for `MAX_WORKERS` 10000 and 50, test server with `STALL_EVERY=30s STALL_FOR=5s`                                                             | `e3/maxworkers-<n>-<repeat>` |

For `e3` the test server is recreated with the stalls before the runs and recreated without them afterwards, also on
failure or Ctrl+C. `run.sh` resets the test server right before the load, so the stalls fall on seconds 25–30 and 55–60
of each run.

### e4: several workers

```bash
bench/scripts/experiment.sh e4
```

For N = 1, 2, 3, one run each: the worker service is scaled to N replicas with the bench limits (all replicas share
cpuset `BENCH_GENERATOR_CPUS`; three workers at 1000 RPS need about 0.27 of a CPU at 0.087 ms CPU per request) and
recreated, the test server is reset, and N single jobs (`GET http://testserver:8080/fixed?delay=10ms&size=1024`, 1000
RPS, 60 s, no ramp-up) are published at once. The script waits for all N `finished` events; if they do not arrive within
60 + 60 s, all N tests are stopped through Redis as in `run.sh` and the run fails. Unlike e1–e3, any number of workers
may be running before the start (Core must still be stopped); after e4, also on failure or Ctrl+C, the worker is scaled
back to 1 replica.

`e4/workers-N.json` holds per-test `status`, `totalRequests`, `errors`, `lateCount`, `serviceTimeMs` and
`responseTimeMs` p50/p95/p99, their summed `totalRequests`, `server.totalRequests`, `server.windowRps` and the CPU
seconds of the `rabbitmq` and `redis` containers over the run (`rabbitmqCpuSeconds`, `redisCpuSeconds`). The raw events
of the N tests are saved as `e4/workers-N.events.json`.

## Summaries

`bench/scripts/summarize.py <experiment>` reads the normalized results `bench/results/<experiment>/*.json` (not the raw
`*.k6.json`, `*.vegeta.json`, `*.worker.json`) and writes `summary.md` and `summary.csv` next to them. Numbers are
rounded to 3 decimals.

```bash
bench/scripts/summarize.py e1
```

- `e1`: per generator, mean ± sample standard deviation over repeats of throughput, `server.windowRps`, server request
  count, latency p50/p95/p99, error rate, CPU per request, memory peak and test server CPU; mean k6 `droppedIterations`
  and worker `lateCount`.
- `e2`: one row per generator and rate with `status`, `elapsedSeconds`, `windowRps`, `windowRps / targetRps`,
  `actualRps`, error rate, p99, CPU per request, memory, test server CPU, `lateCount`, `droppedIterations` and two pass
  columns, `passes (A)` and `passes (B)`, plus the highest passing rate per generator for each criterion. (A) is the
  methodology criterion: `status` is `COMPLETED` (results without `status`, written by an older `run.sh` that failed on
  any other status, count as `COMPLETED`), `windowRps >= 0.99 * targetRps`, `errors == 0` and, for k6,
  `droppedIterations == 0`. (B) is (A) plus `latencyMs` p99 at most 2 × the same generator's p99 at 1000 RPS (`–`
  without a 1000 RPS run): the test server has a fixed 10 ms delay and spare CPU, so a much higher p99 is distortion on
  the generator side, e.g. Vegeta keeps 6000–8000 RPS while its p99 grows to 1.2–1.7 s. `lateCount` is shown but is not
  part of either criterion, since only the worker reports its own lateness.
- `e3`: per `MAX_WORKERS`, mean ± sample standard deviation of `responseTimeMs` and `latencyMs` (service time)
  p50/p95/p99, `lateCount`, `actualRps` and the minimum of `server.perSecond` over the inner seconds 1..duration−2,
  which shows whether arrivals dropped during the stalls.
- `e4`: one row per N with `server.windowRps`, `windowRps / (N × 1000)`, summed `totalRequests`, errors and `lateCount`,
  the highest service time p99 among the tests, `rabbitmqCpuSeconds` and `redisCpuSeconds`.