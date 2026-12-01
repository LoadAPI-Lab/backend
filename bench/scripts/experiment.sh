#!/usr/bin/env bash
set -euo pipefail

usage() {
  echo "usage: experiment.sh e1|e2|e3|e4 [--rates \"a b c\"]" >&2
  exit 2
}

fail() {
  echo "experiment.sh: $*" >&2
  exit 1
}

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
run="$root/bench/scripts/run.sh"
testserver=${TESTSERVER_API:-http://localhost:8080}
pause=5
overhead=15

experiment=${1:-}
[[ $experiment =~ ^e[1234]$ ]] || usage
shift
rates="1000 2000 4000 8000"
while [[ $# -gt 0 ]]; do
  case $1 in
    --rates)
      [[ $experiment == e2 ]] || fail "--rates applies to e2 only"
      rates=${2:-}
      shift 2
      ;;
    *) usage ;;
  esac
done
for rate in $rates; do
  [[ $rate =~ ^[1-9][0-9]*$ ]] || fail "--rates must contain positive integers"
done
[[ -n ${rates// /} ]] || fail "--rates must not be empty"

repeats=${BENCH_EXPERIMENT_REPEATS:-5}
duration=${BENCH_EXPERIMENT_DURATION:-60}
dir=${BENCH_EXPERIMENT_DIR:-$experiment}
[[ $repeats =~ ^[1-9][0-9]*$ ]] || fail "repeats must be a positive integer"
[[ $duration =~ ^[1-9][0-9]*$ ]] || fail "duration must be a positive integer"
[[ $dir != /* && $dir != *..* ]] || fail "the output directory must be relative inside bench/results"

dc() {
  docker compose -f "$root/infra/docker-compose.yml" -f "$root/infra/docker-compose.bench.yml" --profile bench "$@"
}

# e4: N workers with one job each, N = 1 2 3. Core must be stopped; any number of workers may be running.
if [[ $experiment == e4 ]]; then
  # Hidden override for checks: seconds after the planned duration before unfinished tests are stopped.
  deadline_margin=${BENCH_DEADLINE_MARGIN:-60}
  [[ $deadline_margin =~ ^[0-9]+$ ]] || fail "BENCH_DEADLINE_MARGIN must be a non-negative integer"
  url="http://testserver:8080/fixed?delay=10ms&size=1024"
  rate=1000
  counts=(1 2 3)
  results="$root/bench/results"

  [[ -z $(dc ps -q --status running core) ]] || fail "core is running; stop it first: docker compose ... stop core"

  total=${#counts[@]}
  seconds=$((total * (duration + overhead) + (total - 1) * pause))
  echo "experiment e4: $total runs of $duration s, about $((seconds / 60)) min $((seconds % 60)) s, results in bench/results/$dir"
  for n in "${counts[@]}"; do
    echo "  $dir/workers-$n: $n workers, $n jobs of rate=$rate"
  done

  restore_worker() {
    local code=$?
    echo "scaling the worker back to 1 replica"
    dc up -d --force-recreate --no-deps --scale worker=1 worker >/dev/null 2>&1 \
      || echo "experiment.sh: cannot scale the worker back to 1 replica" >&2
    exit "$code"
  }
  trap restore_worker EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM

  redis_stop() {
    local subscribers
    dc exec -T redis redis-cli SET "stopped:$1" 1 EX 86400 >/dev/null || return 1
    subscribers=$(dc exec -T redis redis-cli PUBLISH "stop:$1" "") || return 1
    echo "experiment.sh: $(date -u +%T.%3N) stop command sent for $1 (subscribers: $subscribers)" >&2
  }

  cgroup_of() {
    local pid path
    pid=$(docker inspect -f '{{.State.Pid}}' "$1")
    path=$(sed -n 's/^0:://p' "/proc/$pid/cgroup")
    [[ -n $path ]] || fail "no cgroup v2 entry in /proc/$pid/cgroup"
    [[ -f /sys/fs/cgroup$path/cpu.stat ]] || fail "/sys/fs/cgroup$path/cpu.stat does not exist"
    echo "/sys/fs/cgroup$path"
  }

  service_cgroup() {
    local container
    container=$(dc ps -q --status running "$1")
    [[ $(wc -l <<<"$container") -eq 1 && -n $container ]] || fail "$1 container is not running"
    cgroup_of "$container"
  }

  cpu_usec() {
    awk '$1 == "usage_usec" { print $2 }' "$1/cpu.stat"
  }

  # One e4 run with $1 workers. Runs in a subshell; on any exit while tests may be running, they are stopped
  # through Redis, and the next run (or restore_worker) recreates the worker containers.
  run_e4() {
    # Not local: the EXIT trap of the subshell reads them after the function returns.
    n=$1 name="$dir/workers-$1" test_ids=() load_active=0
    tmp=$(mktemp -d)
    local i
    stop_tests() {
      local id
      for id in "${test_ids[@]}"; do
        redis_stop "$id" || echo "experiment.sh: cannot send the stop command for $id" >&2
      done
    }
    trap 'code=$?; [[ $load_active -eq 0 ]] || stop_tests; rm -rf "$tmp"; exit "$code"' EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM

    echo "$name: scaling the worker to $n replicas"
    dc up -d --force-recreate --no-deps --scale "worker=$n" worker >/dev/null 2>&1 \
      || fail "cannot scale the worker to $n replicas"
    local containers ready container
    containers=$(dc ps -q --status running worker)
    [[ $(grep -c . <<<"$containers") -eq $n ]] || fail "expected $n running worker containers after scaling"
    for container in $containers; do
      ready=0
      for _ in $(seq 60); do
        if docker logs "$container" 2>&1 | grep -q 'waiting for jobs'; then
          ready=1
          break
        fi
        sleep 0.5
      done
      [[ $ready -eq 1 ]] || fail "worker $container did not report 'waiting for jobs' within 30 s"
    done

    curl -sSf -X POST "$testserver/admin/reset" >/dev/null || fail "cannot reset the test server at $testserver"

    local rabbitmq_cgroup redis_cgroup rabbitmq_before redis_before
    rabbitmq_cgroup=$(service_cgroup rabbitmq)
    redis_cgroup=$(service_cgroup redis)
    rabbitmq_before=$(cpu_usec "$rabbitmq_cgroup")
    redis_before=$(cpu_usec "$redis_cgroup")

    # publish-job.sh names the test <file name>-<unix time>, so every job gets its own file name.
    for ((i = 1; i <= n; i++)); do
      python3 - "$tmp/e4-workers-$n-$i.json" "$url" "$rate" "$duration" <<'PY'
import json, sys

path, url, rate, duration = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
json.dump({
    "testId": "replaced-by-publish-script",
    "type": "single",
    "config": {
        "target": {"method": "GET", "url": url},
        "targetRps": rate,
        "durationSeconds": duration,
        "rampUpSeconds": 0,
    },
}, open(path, "w"))
PY
    done
    load_active=1
    for ((i = 1; i <= n; i++)); do
      "$root/bench/scripts/publish-job.sh" "$tmp/e4-workers-$n-$i.json" >/dev/null 2>"$tmp/publish.err" \
        || { cat "$tmp/publish.err" >&2; fail "cannot publish job $i of $n"; }
      test_ids+=("$(head -1 "$tmp/publish.err")")
    done
    echo "$name: published ${test_ids[*]}"

    # Polls test_results until the finished events of all tests arrive or the deadline passes.
    local until=$((SECONDS + duration + deadline_margin)) events="$results/$name.events.json"
    mkdir -p "$(dirname "$events")"
    : >"$tmp/events"
    while true; do
      sleep 2
      "$root/bench/scripts/read-results.sh" --consume >>"$tmp/events" || fail "cannot read test_results"
      if python3 - "$tmp/events" "$events" "${test_ids[@]}" <<'PY'
import json, sys

source, out, ids = sys.argv[1], sys.argv[2], sys.argv[3:]
events = []
for line in open(source):
    try:
        event = json.loads(line)
    except ValueError:
        continue
    if isinstance(event, dict) and event.get("testId") in ids:
        events.append(event)
json.dump(events, open(out, "w"), indent=2)
finished = {e["testId"] for e in events if e.get("eventType") == "finished"}
sys.exit(0 if finished >= set(ids) else 1)
PY
      then
        break
      fi
      if [[ $SECONDS -ge $until ]]; then
        echo "experiment.sh: $(date -u +%T.%3N) not all finished events within $((duration + deadline_margin)) s, stopping the tests" >&2
        stop_tests
        load_active=0
        fail "$name: not all $n tests finished in time"
      fi
    done
    load_active=0

    local rabbitmq_after redis_after
    rabbitmq_after=$(cpu_usec "$rabbitmq_cgroup")
    redis_after=$(cpu_usec "$redis_cgroup")
    curl -sSf "$testserver/admin/stats" >"$tmp/stats.json" || fail "cannot read test server stats"

    python3 - "$n" "$rate" "$duration" "$url" "$rabbitmq_before" "$rabbitmq_after" "$redis_before" "$redis_after" \
      "$tmp/stats.json" "$events" "$results/$name.json" "${test_ids[@]}" <<'PY'
import json, sys

(n, rate, duration, url, rabbitmq_before, rabbitmq_after, redis_before, redis_after,
 stats_path, events_path, out_path), ids = sys.argv[1:12], sys.argv[12:]
n, rate, duration = int(n), int(rate), int(duration)
stats = json.load(open(stats_path))
finished = {e["testId"]: e for e in json.load(open(events_path)) if e.get("eventType") == "finished"}


def latency(values):
    values = values or {}
    return {name: round(values[key], 3) if values.get(key) is not None else None
            for name, key in (("p50", "p50Ms"), ("p95", "p95Ms"), ("p99", "p99Ms"))}


tests = []
for test_id in ids:
    event = finished[test_id]
    if event.get("status") not in ("COMPLETED", "STOPPED"):
        sys.exit(f"experiment.sh: worker test {test_id} ended with status {event.get('status')}: "
                 f"{event.get('reason', 'no reason')}")
    target = event["result"]["targets"][0]
    tests.append({
        "testId": test_id,
        "status": event["status"],
        "totalRequests": target["totalRequests"],
        "errors": target["errorCount"],
        "lateCount": target.get("lateCount", 0),
        "serviceTimeMs": latency(target.get("serviceTime")),
        "responseTimeMs": latency(target.get("responseTime")),
    })

# Same window as run.sh: the inner seconds 1..duration-1, seconds the server did not reach count as zero.
inner = (stats["perSecond"][1:duration] + [0] * duration)[: duration - 1]
window_rps = round(sum(inner) / len(inner), 3) if inner else None
result = {
    "workers": n,
    "targetRpsPerTest": rate,
    "durationSeconds": duration,
    "url": url,
    "tests": tests,
    "totalRequests": sum(t["totalRequests"] for t in tests),
    "server": {
        "totalRequests": stats["totalRequests"],
        "perSecond": stats["perSecond"],
        "windowRps": window_rps,
    },
    "rabbitmqCpuSeconds": round((int(rabbitmq_after) - int(rabbitmq_before)) / 1e6, 6),
    "redisCpuSeconds": round((int(redis_after) - int(redis_before)) / 1e6, 6),
}
json.dump(result, open(out_path, "w"), indent=2)
print(f"workers={n} window={window_rps} rps ({window_rps / (n * rate) if window_rps else 0:.3f} of target) "
      f"total={result['totalRequests']} server={stats['totalRequests']} "
      f"rabbitmq={result['rabbitmqCpuSeconds']} s redis={result['redisCpuSeconds']} s")
PY
  }

  failed=()
  index=0
  for n in "${counts[@]}"; do
    index=$((index + 1))
    [[ $index -eq 1 ]] || sleep "$pause"
    # errexit is ignored inside a subshell used as a condition, so it is enabled explicitly for the run.
    set +e
    (
      set -e
      run_e4 "$n"
    )
    code=$?
    set -e
    if [[ $code -ne 0 ]]; then
      echo "experiment.sh: run $dir/workers-$n failed" >&2
      failed+=("$dir/workers-$n")
    fi
  done

  if [[ ${#failed[@]} -gt 0 ]]; then
    fail "${#failed[@]} of $total runs failed: ${failed[*]}"
  fi
  echo "experiment e4 done: bench/results/$dir"
  exit 0
fi

generators=(worker k6 vegeta)
plan=()
case $experiment in
  e1)
    for ((r = 1; r <= repeats; r++)); do
      for ((i = 0; i < ${#generators[@]}; i++)); do
        g=${generators[$(((r - 1 + i) % ${#generators[@]}))]}
        plan+=("$g 1000 10000 $dir/$g-$r")
      done
    done
    ;;
  e2)
    for rate in $rates; do
      for g in "${generators[@]}"; do
        plan+=("$g $rate 10000 $dir/$g-$rate")
      done
    done
    ;;
  e3)
    for n in 10000 50; do
      for ((r = 1; r <= repeats; r++)); do
        plan+=("worker 1000 $n $dir/maxworkers-$n-$r")
      done
    done
    ;;
esac

[[ -z $(dc ps -q --status running core) ]] || fail "core is running; stop it first: docker compose ... stop core"
workers=$(dc ps -q --status running worker | wc -l)
[[ $workers -eq 1 ]] || fail "exactly one running worker container is required, found $workers"

total=${#plan[@]}
seconds=$((total * (duration + overhead) + (total - 1) * pause))
echo "experiment $experiment: $total runs of $duration s, about $((seconds / 60)) min $((seconds % 60)) s, results in bench/results/$dir"
for entry in "${plan[@]}"; do
  read -r g rate n name <<<"$entry"
  echo "  $name: $g rate=$rate$([[ $experiment == e3 ]] && echo " max-workers=$n")"
done

recreate_testserver() {
  dc up -d --force-recreate --no-deps testserver >/dev/null 2>&1 || return 1
  for _ in $(seq 60); do
    curl -sSf "$testserver/admin/stats" >/dev/null 2>&1 && return 0
    sleep 0.5
  done
  return 1
}

restore_testserver() {
  echo "recreating testserver without stalls"
  STALL_EVERY= STALL_FOR= recreate_testserver || echo "experiment.sh: cannot recreate testserver without stalls" >&2
}

if [[ $experiment == e3 ]]; then
  trap restore_testserver EXIT
  echo "recreating testserver with STALL_EVERY=30s STALL_FOR=5s"
  STALL_EVERY=30s STALL_FOR=5s recreate_testserver || fail "cannot recreate testserver with stalls"
fi

failed=()
index=0
for entry in "${plan[@]}"; do
  read -r g rate n name <<<"$entry"
  index=$((index + 1))
  [[ $index -eq 1 ]] || sleep "$pause"
  if ! "$run" --generator "$g" --rate "$rate" --duration "$duration" --max-workers "$n" --out "$name"; then
    echo "experiment.sh: run $name failed" >&2
    failed+=("$name")
  fi
done

if [[ ${#failed[@]} -gt 0 ]]; then
  fail "${#failed[@]} of $total runs failed: ${failed[*]}"
fi
echo "experiment $experiment done: bench/results/$dir"
