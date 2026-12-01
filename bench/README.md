# Benchmarks

Run test jobs against the local stack and read the results.

Start the stack first: see [infra/README.md](../infra/README.md).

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

Compares the worker with k6 and Vegeta under identical CPU and memory limits. `infra/docker-compose.bench.yml` is used only for measurements, always together with the main file. The `bench` profile adds the idle `k6` and `vegeta` containers; runs are started in them with `docker compose exec`.

```bash
alias dcb='docker compose -f infra/docker-compose.yml -f infra/docker-compose.bench.yml --profile bench'
dcb up -d --build redis rabbitmq testserver worker k6 vegeta
```

Core must be stopped during measurements, otherwise it consumes `test_results` and the scripts cannot read the worker results:

```bash
dcb stop core
```

Check the applied limits:

```bash
docker inspect -f '{{.Name}} cpuset={{.HostConfig.CpusetCpus}} mem={{.HostConfig.Memory}} swap={{.HostConfig.MemorySwap}}' \
  $(dcb ps -q worker k6 vegeta testserver)
```

| Variable | Default | Applies to |
|---|---|---|
| `BENCH_GENERATOR_CPUS` | `2` | worker, k6, vegeta |
| `BENCH_GENERATOR_MEM` | `1g` | worker, k6, vegeta (memory and memory+swap) |
| `BENCH_GOMEMLIMIT` | `900MiB` | worker, k6, vegeta |
| `BENCH_TARGET_CPUS` | `4-7` | testserver |
| `BENCH_INFRA_CPUS` | `0-1` | redis, rabbitmq, postgres, core |
| `MAX_WORKERS` | `10000` | worker |
| `BENCH_UID`, `BENCH_GID` | `1000` | k6, vegeta user, must own `bench/results` |
| `K6_VERSION` | `2.3.0` | k6 image |
| `VEGETA_VERSION` | `12.13.0` | vegeta image |

The CPU defaults fit a 4-core / 8-thread CPU with SMT pairs 0-1, 2-3, 4-5, 6-7: infrastructure on core 0, the generator alone on core 1 (CPU 3 stays idle), the test server on cores 2-3. Check the layout with `lscpu -e=CPU,CORE`.
