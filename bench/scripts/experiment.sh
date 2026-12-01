#!/usr/bin/env bash
set -euo pipefail

usage() {
  echo "usage: experiment.sh e1|e2|e3 [--rates \"a b c\"]" >&2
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
[[ $experiment =~ ^e[123]$ ]] || usage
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
