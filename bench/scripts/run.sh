#!/usr/bin/env bash
set -euo pipefail

usage() {
  echo "usage: run.sh --generator worker|k6|vegeta --rate N --duration SECONDS --out NAME [--url URL] [--max-workers N]" >&2
  exit 2
}

fail() {
  echo "run.sh: $*" >&2
  exit 1
}

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
results="$root/bench/results"
testserver=${TESTSERVER_API:-http://localhost:8080}

generator=""
rate=""
duration=""
name=""
url="http://testserver:8080/fixed?delay=10ms&size=1024"
max_workers=10000

while [[ $# -gt 0 ]]; do
  case $1 in
    --generator) generator=${2:-}; shift 2 ;;
    --rate) rate=${2:-}; shift 2 ;;
    --duration) duration=${2:-}; shift 2 ;;
    --out) name=${2:-}; shift 2 ;;
    --url) url=${2:-}; shift 2 ;;
    --max-workers) max_workers=${2:-}; shift 2 ;;
    *) usage ;;
  esac
done

[[ $generator =~ ^(worker|k6|vegeta)$ ]] || usage
[[ $rate =~ ^[1-9][0-9]*$ ]] || fail "--rate must be a positive integer"
[[ $duration =~ ^[1-9][0-9]*$ ]] || fail "--duration must be a positive integer"
[[ $max_workers =~ ^[1-9][0-9]*$ ]] || fail "--max-workers must be a positive integer"
[[ -n $name && $name != /* && $name != *..* ]] || fail "--out must be a relative name inside bench/results"
[[ -n $url ]] || fail "--url must not be empty"

dc() {
  docker compose -f "$root/infra/docker-compose.yml" -f "$root/infra/docker-compose.bench.yml" --profile bench "$@"
}

# Hidden override for checks: seconds after the planned duration before an unfinished worker test is stopped.
deadline_margin=${BENCH_DEADLINE_MARGIN:-60}
[[ $deadline_margin =~ ^[0-9]+$ ]] || fail "BENCH_DEADLINE_MARGIN must be a non-negative integer"
stop_wait=30

out="$results/$name.json"
raw="$results/$name.$generator.json"
mkdir -p "$(dirname "$out")"
tmp=$(mktemp -d)

# While load_active is 1, load from this run may still be running. On any exit in that state the load is killed,
# so no run leaks load into the next one.
load_active=0
test_id=""

redis_stop() {
  local subscribers
  dc exec -T redis redis-cli SET "stopped:$1" 1 EX 86400 >/dev/null || return 1
  subscribers=$(dc exec -T redis redis-cli PUBLISH "stop:$1" "") || return 1
  echo "run.sh: $(date -u +%T.%3N) stop command sent for $1 (subscribers: $subscribers)" >&2
}

kill_load() {
  if [[ $generator == worker && -n $test_id ]]; then
    redis_stop "$test_id" || echo "run.sh: cannot send the stop command for $test_id" >&2
  fi
  echo "run.sh: recreating the $generator container to kill the remaining load" >&2
  dc up -d --force-recreate --no-deps "$generator" >/dev/null 2>&1 \
    || echo "run.sh: cannot recreate the $generator container, load may still be running" >&2
  load_active=0
}

cleanup() {
  local code=$?
  [[ $load_active -eq 0 ]] || kill_load
  rm -rf "$tmp"
  exit "$code"
}
# Polls test_results until the finished event of $test_id arrives (saved to $raw) or SECONDS reaches $1.
wait_finished() {
  local until=$1
  while true; do
    sleep 2
    "$root/bench/scripts/read-results.sh" --consume >"$tmp/events" || fail "cannot read test_results"
    if python3 - "$tmp/events" "$test_id" "$raw" <<'PY'
import json, sys

events, test_id, raw = sys.argv[1], sys.argv[2], sys.argv[3]
for line in open(events):
    line = line.strip()
    if not line:
        continue
    try:
        event = json.loads(line)
    except ValueError:
        continue
    if event.get("testId") == test_id and event.get("eventType") == "finished":
        json.dump(event, open(raw, "w"), indent=2)
        sys.exit(0)
sys.exit(1)
PY
    then
      return 0
    fi
    [[ $SECONDS -lt $until ]] || return 1
  done
}

trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if [[ -n $(dc ps -q --status running core) ]]; then
  fail "core is running; stop it first: docker compose ... stop core"
fi
if [[ $generator == worker ]]; then
  workers=$(dc ps -q --status running worker | wc -l)
  [[ $workers -eq 1 ]] || fail "exactly one running worker container is required, found $workers"
fi

MAX_WORKERS=$max_workers dc up -d --force-recreate --no-deps "$generator" >/dev/null 2>&1 \
  || fail "cannot recreate the $generator container"
container=$(dc ps -q --status running "$generator")
[[ $(wc -l <<<"$container") -eq 1 && -n $container ]] || fail "$generator container is not running after recreate"

if [[ $generator == worker ]]; then
  ready=0
  for _ in $(seq 60); do
    if docker logs "$container" 2>&1 | grep -q 'waiting for jobs'; then
      ready=1
      break
    fi
    sleep 0.5
  done
  [[ $ready -eq 1 ]] || fail "the worker did not report 'waiting for jobs' within 30 s"
fi

curl -sSf -X POST "$testserver/admin/reset" >/dev/null || fail "cannot reset the test server at $testserver"

cgroup_of() {
  local pid path
  pid=$(docker inspect -f '{{.State.Pid}}' "$1")
  path=$(sed -n 's/^0:://p' "/proc/$pid/cgroup")
  [[ -n $path ]] || fail "no cgroup v2 entry in /proc/$pid/cgroup"
  [[ -f /sys/fs/cgroup$path/cpu.stat ]] || fail "/sys/fs/cgroup$path/cpu.stat does not exist"
  echo "/sys/fs/cgroup$path"
}

cgroup=$(cgroup_of "$container")
[[ -f $cgroup/memory.peak ]] || fail "$cgroup/memory.peak does not exist (cgroup v2 with Linux 5.19+ is required)"
server_container=$(dc ps -q --status running testserver)
[[ $(wc -l <<<"$server_container") -eq 1 && -n $server_container ]] || fail "testserver container is not running"
server_cgroup=$(cgroup_of "$server_container")

cpu_usec() {
  awk '$1 == "usage_usec" { print $2 }' "$1/cpu.stat"
}

server_cpu_before=$(cpu_usec "$server_cgroup")
cpu_before=$(cpu_usec "$cgroup")
cpu_attack=""
server_cpu_after=""
finished_at=""
started_at=$(date -u +%Y-%m-%dT%H:%M:%S.%3NZ)

load_active=1
case $generator in
  k6)
    dc exec -T \
      -e TARGET_URL="$url" -e RATE="$rate" -e DURATION="$duration" \
      -e OUT="$name.k6.json" -e MAX_VUS=10000 \
      k6 k6 run --quiet /scripts/fixed.js >"$tmp/k6.log" 2>&1 \
      || { cat "$tmp/k6.log" >&2; fail "k6 run failed"; }
    load_active=0
    ;;
  vegeta)
    printf -v attack 'echo %q | vegeta attack -rate=%s/s -duration=%ss -timeout=10s -max-workers=10000 -max-body=0 -output=%q' \
      "GET $url" "$rate" "$duration" "/results/$name.bin"
    dc exec -T vegeta sh -c "$attack" >"$tmp/vegeta.log" 2>&1 \
      || { cat "$tmp/vegeta.log" >&2; fail "vegeta attack failed"; }
    load_active=0
    finished_at=$(date -u +%Y-%m-%dT%H:%M:%S.%3NZ)
    cpu_attack=$(cpu_usec "$cgroup")
    server_cpu_after=$(cpu_usec "$server_cgroup")
    dc exec -T vegeta vegeta report -type=json -output="/results/$name.vegeta.json" "/results/$name.bin" >"$tmp/vegeta.log" 2>&1 \
      || { cat "$tmp/vegeta.log" >&2; fail "vegeta report failed"; }
    ;;
  worker)
    job="$tmp/bench-worker.json"
    python3 - "$job" "$url" "$rate" "$duration" <<'PY'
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
    "$root/bench/scripts/publish-job.sh" "$job" >/dev/null 2>"$tmp/publish.err" \
      || { cat "$tmp/publish.err" >&2; fail "cannot publish the worker job"; }
    test_id=$(head -1 "$tmp/publish.err")
    if ! wait_finished $((SECONDS + duration + deadline_margin)); then
      echo "run.sh: $(date -u +%T.%3N) no finished event for $test_id within $((duration + deadline_margin)) s, stopping the test" >&2
      redis_stop "$test_id" || echo "run.sh: cannot send the stop command for $test_id" >&2
      if ! wait_finished $((SECONDS + stop_wait)); then
        kill_load
        fail "no finished event for $test_id within $stop_wait s after the stop command"
      fi
      echo "run.sh: $(date -u +%T.%3N) $test_id finished after the stop command" >&2
    fi
    load_active=0
    snapshots="$results/$name.snapshots.jsonl"
    dc exec -T redis redis-cli --raw LRANGE "snapshot-history:$test_id" 0 -1 >"$tmp/snapshots" \
      || fail "cannot read snapshot-history:$test_id from redis"
    grep -v '^[[:space:]]*$' "$tmp/snapshots" >"$snapshots" || true
    [[ -s $snapshots ]] || echo "run.sh: warning: snapshot-history:$test_id is empty" >&2
    ;;
esac

finished_at=${finished_at:-$(date -u +%Y-%m-%dT%H:%M:%S.%3NZ)}
cpu_after=$(cpu_usec "$cgroup")
server_cpu_after=${server_cpu_after:-$(cpu_usec "$server_cgroup")}
cpu_attack=${cpu_attack:-$cpu_after}
memory_peak=$(cat "$cgroup/memory.peak")

curl -sSf "$testserver/admin/stats" >"$tmp/stats.json" || fail "cannot read test server stats"

python3 - "$generator" "$rate" "$duration" "$url" "$max_workers" "$started_at" "$finished_at" \
  "$cpu_before" "$cpu_attack" "$cpu_after" "$server_cpu_before" "$server_cpu_after" "$memory_peak" "$tmp/stats.json" "$raw" "$out" <<'PY'
import json, sys
from datetime import datetime

(generator, rate, duration, url, max_workers, started_at, finished_at,
 cpu_before, cpu_attack, cpu_after, server_cpu_before, server_cpu_after, memory_peak, stats_path, raw_path, out_path) = sys.argv[1:]
rate, duration = int(rate), int(duration)
raw = json.load(open(raw_path))
stats = json.load(open(stats_path))
extra = {}


def latency(values, keys, scale=1.0):
    return {name: round(values[key] * scale, 3) if values.get(key) is not None else None
            for name, key in zip(("p50", "p95", "p99"), keys)}


def parse_time(value):
    # The worker may send more than 6 fractional digits; datetime accepts at most 6.
    value = value.replace("Z", "+00:00")
    if "." in value:
        head, rest = value.split(".", 1)
        digits = "".join(c for c in rest if c.isdigit())
        value = f"{head}.{(digits + '000000')[:6]}{rest[len(digits):]}"
    return datetime.fromisoformat(value)


status = "COMPLETED"


if generator == "worker":
    status = raw.get("status")
    if status not in ("COMPLETED", "STOPPED"):
        sys.exit(f"run.sh: worker test {raw.get('testId')} ended with status {raw.get('status')}: {raw.get('reason', 'no reason')}")
    started_at, finished_at = raw.get("startedAt", started_at), raw.get("finishedAt", finished_at)
    target = raw["result"]["targets"][0]
    total, success, errors = target["totalRequests"], target["successCount"], target["errorCount"]
    keys = ("p50Ms", "p95Ms", "p99Ms")
    latency_ms = latency(target.get("serviceTime") or {}, keys)
    extra["responseTimeMs"] = latency(target.get("responseTime") or {}, keys)
    extra["lateCount"] = target.get("lateCount", 0)
elif generator == "k6":
    metrics = raw["metrics"]
    total = int(metrics["http_reqs"]["values"]["count"])
    errors = int(metrics["http_req_failed"]["values"]["passes"])
    success = total - errors
    durations = metrics.get("http_req_duration{expected_response:true}", {}).get("values", {})
    latency_ms = latency(durations if success else {}, ("p(50)", "p(95)", "p(99)"))
    extra["droppedIterations"] = int(metrics.get("dropped_iterations", {}).get("values", {}).get("count", 0))
else:
    total = int(raw["requests"])
    success = round(raw["success"] * total)
    errors = total - success
    latency_ms = latency(raw["latencies"], ("50th", "95th", "99th"), 1e-6)

# Seconds 0 and the last one are partial: the counters are reset just before the load starts.
# Seconds the server did not reach count as zero.
inner = (stats["perSecond"][1:duration] + [0] * duration)[: duration - 1]
window_rps = round(sum(inner) / len(inner), 3) if inner else None
usage_seconds = (int(cpu_after) - int(cpu_before)) / 1e6
attack_seconds = (int(cpu_attack) - int(cpu_before)) / 1e6
result = {
    "generator": generator,
    "targetRps": rate,
    "durationSeconds": duration,
    "url": url,
    "status": status,
}
if generator == "worker":
    result["maxWorkers"] = int(max_workers)
result.update({
    "startedAt": started_at,
    "finishedAt": finished_at,
    "elapsedSeconds": round((parse_time(finished_at) - parse_time(started_at)).total_seconds(), 3),
    "requests": {
        "total": total,
        "success": success,
        "errors": errors,
        "errorRate": round(errors / total, 6) if total else 0,
    },
    "actualRps": round(total / duration, 3),
    "latencyMs": latency_ms,
    "cpu": {
        "usageSeconds": round(usage_seconds, 6),
        "msPerRequest": round(usage_seconds * 1000 / total, 6) if total else None,
        "attackSeconds": round(attack_seconds, 6),
        "attackMsPerRequest": round(attack_seconds * 1000 / total, 6) if total else None,
    },
    "memoryPeakMiB": round(int(memory_peak) / 1048576, 3),
    "server": {
        "totalRequests": stats["totalRequests"],
        "perSecond": stats["perSecond"],
        "windowRps": window_rps,
        "cpuUsageSeconds": round((int(server_cpu_after) - int(server_cpu_before)) / 1e6, 6),
    },
})
result.update(extra)
json.dump(result, open(out_path, "w"), indent=2)
print(f"{generator} status={status} target={rate} rps window={window_rps} rps "
      f"elapsed={result['elapsedSeconds']} s actual={result['actualRps']} rps "
      f"p99={latency_ms['p99']} ms cpu={result['cpu']['msPerRequest']} ms/req "
      f"mem={result['memoryPeakMiB']} MiB")
PY
