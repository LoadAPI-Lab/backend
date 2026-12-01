#!/usr/bin/env python3
import csv
import json
import statistics
import sys
from pathlib import Path

RAW_SUFFIXES = (".k6.json", ".vegeta.json", ".worker.json", ".events.json")
GENERATORS = ("worker", "k6", "vegeta")


def get(data, path):
    for key in path.split("."):
        if not isinstance(data, dict) or key not in data:
            return None
        data = data[key]
    return data


def fmt(value):
    if value is None:
        return "–"
    if isinstance(value, bool):
        return "yes" if value else "no"
    text = f"{round(value, 3):.3f}".rstrip("0").rstrip(".")
    return "0" if text == "-0" else text


def mean_sd(values):
    values = [v for v in values if v is not None]
    if not values:
        return None, None, 0
    mean = statistics.fmean(values)
    sd = statistics.stdev(values) if len(values) > 1 else None
    return mean, sd, len(values)


def markdown_table(header, rows):
    lines = ["| " + " | ".join(header) + " |", "|" + "|".join("---" for _ in header) + "|"]
    lines += ["| " + " | ".join(row) + " |" for row in rows]
    return "\n".join(lines)


def load(directory):
    runs = []
    for path in sorted(directory.glob("*.json")):
        if path.name.endswith(RAW_SUFFIXES):
            continue
        runs.append((path.stem, json.load(open(path))))
    return runs


def window_rps(run):
    # Results written before windowRps existed: compute it the same way as run.sh.
    value = get(run, "server.windowRps")
    if value is not None:
        return value
    duration = run.get("durationSeconds", 60)
    inner = ((get(run, "server.perSecond") or [])[1:duration] + [0] * duration)[: duration - 1]
    return sum(inner) / len(inner) if inner else None


def e2_passes(run):
    window, target = window_rps(run), run["targetRps"]
    return (run.get("status") == "COMPLETED"
            and window is not None and window >= 0.99 * target
            and get(run, "requests.errors") == 0
            and (run["generator"] != "k6" or get(run, "droppedIterations") == 0)
            and (run["generator"] != "worker" or get(run, "lateCount") == 0))


def min_per_second(run):
    per_second = get(run, "server.perSecond") or []
    window = per_second[1 : run.get("durationSeconds", 60) - 1]
    return min(window) if window else None


def grouped_stats(groups, metrics, title_of):
    keys = list(groups)
    header = ["Metric"] + [title_of(k) for k in keys]
    md_rows, csv_rows = [], []
    for label, extract, with_sd in metrics:
        cells = [label]
        for key in keys:
            mean, sd, n = mean_sd([extract(run) for run in groups[key]])
            cells.append(f"{fmt(mean)} ± {fmt(sd)}" if with_sd and mean is not None else fmt(mean))
            csv_rows.append([key, label, n, fmt(mean), fmt(sd) if with_sd else ""])
        md_rows.append(cells)
    counts = "Runs: " + ", ".join(f"{title_of(k)} {len(groups[k])}" for k in keys)
    return markdown_table(header, md_rows), counts, csv_rows


def summarize_e1(runs):
    groups = {g: [r for _, r in runs if r["generator"] == g] for g in GENERATORS}
    groups = {g: v for g, v in groups.items() if v}
    metrics = [
        ("actualRps", lambda r: get(r, "actualRps"), True),
        ("server.windowRps", window_rps, True),
        ("server.totalRequests", lambda r: get(r, "server.totalRequests"), True),
        ("latencyMs p50", lambda r: get(r, "latencyMs.p50"), True),
        ("latencyMs p95", lambda r: get(r, "latencyMs.p95"), True),
        ("latencyMs p99", lambda r: get(r, "latencyMs.p99"), True),
        ("errorRate", lambda r: get(r, "requests.errorRate"), True),
        ("cpu.attackMsPerRequest", lambda r: get(r, "cpu.attackMsPerRequest"), True),
        ("cpu.msPerRequest", lambda r: get(r, "cpu.msPerRequest"), True),
        ("memoryPeakMiB", lambda r: get(r, "memoryPeakMiB"), True),
        ("server.cpuUsageSeconds", lambda r: get(r, "server.cpuUsageSeconds"), True),
        ("droppedIterations (k6, mean)", lambda r: get(r, "droppedIterations"), False),
        ("lateCount (worker, mean)", lambda r: get(r, "lateCount"), False),
    ]
    table, counts, csv_rows = grouped_stats(groups, metrics, str)
    md = f"# E1 summary\n\nMean ± sample standard deviation over repeats. {counts}.\n\n{table}\n"
    return md, ["generator", "metric", "n", "mean", "stdev"], csv_rows


def summarize_e2(runs):
    order = {g: i for i, g in enumerate(GENERATORS)}
    runs = sorted((r for _, r in runs), key=lambda r: (order.get(r["generator"], 99), r["targetRps"]))
    header = ["generator", "targetRps", "status", "elapsedSeconds", "windowRps", "windowRps/target",
              "actualRps", "errorRate", "latencyMs p99",
              "cpu.attackMsPerRequest", "memoryPeakMiB", "server.cpuUsageSeconds", "lateCount",
              "droppedIterations", "passes"]
    rows, best = [], {}
    for r in runs:
        target = r["targetRps"]
        passes = e2_passes(r)
        window = window_rps(r)
        if passes:
            best[r["generator"]] = max(best.get(r["generator"], 0), target)
        rows.append([r["generator"], fmt(target), r.get("status") or "–", fmt(r.get("elapsedSeconds")),
                     fmt(window), fmt(window / target if window is not None else None), fmt(r["actualRps"]),
                     fmt(get(r, "requests.errorRate")), fmt(get(r, "latencyMs.p99")),
                     fmt(get(r, "cpu.attackMsPerRequest")), fmt(get(r, "memoryPeakMiB")),
                     fmt(get(r, "server.cpuUsageSeconds")), fmt(get(r, "lateCount")),
                     fmt(get(r, "droppedIterations")), fmt(passes)])
    generators = sorted({r["generator"] for r in runs}, key=lambda g: order.get(g, 99))
    best_rows = [[g, fmt(best.get(g))] for g in generators]
    md = ("# E2 summary\n\nA step passes when status is COMPLETED, windowRps >= 0.99 * targetRps, errors == 0, "
          "droppedIterations == 0 (k6) and lateCount == 0 (worker). windowRps is the mean of server.perSecond over "
          "the inner seconds 1..duration-1, the requests that reached the test server during the planned test time; "
          "actualRps (total / duration) does not show requests sent after the planned end.\n\n"
          + markdown_table(header, rows)
          + "\n\n## Highest passing rate\n\n"
          + markdown_table(["generator", "targetRps"], best_rows) + "\n")
    return md, header, rows


def summarize_e3(runs):
    groups = {}
    for _, r in sorted(runs, key=lambda item: -(item[1].get("maxWorkers") or 0)):
        groups.setdefault(r.get("maxWorkers"), []).append(r)
    metrics = [
        ("responseTimeMs p50", lambda r: get(r, "responseTimeMs.p50"), True),
        ("responseTimeMs p95", lambda r: get(r, "responseTimeMs.p95"), True),
        ("responseTimeMs p99", lambda r: get(r, "responseTimeMs.p99"), True),
        ("latencyMs (service time) p50", lambda r: get(r, "latencyMs.p50"), True),
        ("latencyMs (service time) p95", lambda r: get(r, "latencyMs.p95"), True),
        ("latencyMs (service time) p99", lambda r: get(r, "latencyMs.p99"), True),
        ("lateCount", lambda r: get(r, "lateCount"), True),
        ("actualRps", lambda r: get(r, "actualRps"), True),
        ("min server.perSecond", min_per_second, True),
    ]
    table, counts, csv_rows = grouped_stats(groups, metrics, lambda n: f"MAX_WORKERS={n}")
    md = (f"# E3 summary\n\nMean ± sample standard deviation over repeats. {counts}. "
          "min server.perSecond is the lowest per-second arrival count at the test server "
          "over the inner seconds 1..duration-2.\n\n" + table + "\n")
    return md, ["maxWorkers", "metric", "n", "mean", "stdev"], csv_rows


def summarize_e4(runs):
    runs = sorted((r for _, r in runs), key=lambda r: r["workers"])
    header = ["workers", "server.windowRps", "windowRps / (workers * 1000)", "totalRequests", "errors", "lateCount",
              "max serviceTimeMs p99", "rabbitmqCpuSeconds", "redisCpuSeconds"]
    rows = []
    for r in runs:
        tests = r.get("tests") or []
        window = get(r, "server.windowRps")
        target = r["workers"] * r.get("targetRpsPerTest", 1000)
        p99s = [v for v in (get(t, "serviceTimeMs.p99") for t in tests) if v is not None]
        rows.append([fmt(r["workers"]), fmt(window), fmt(window / target if window is not None else None),
                     fmt(r.get("totalRequests")), fmt(sum(t.get("errors", 0) for t in tests)),
                     fmt(sum(t.get("lateCount", 0) for t in tests)), fmt(max(p99s) if p99s else None),
                     fmt(r.get("rabbitmqCpuSeconds")), fmt(r.get("redisCpuSeconds"))])
    md = ("# E4 summary\n\nOne run per number of workers, each worker runs one job of 1000 RPS. totalRequests, errors "
          "and lateCount are summed over the tests; max serviceTimeMs p99 is the highest p99 among them. windowRps is the "
          "mean of server.perSecond over the inner seconds 1..duration-1. rabbitmqCpuSeconds and redisCpuSeconds are the "
          "container CPU from just before the jobs are published until all finished events arrive.\n\n"
          + markdown_table(header, rows) + "\n")
    return md, header, rows


def main():
    if len(sys.argv) != 2:
        sys.exit("usage: summarize.py <experiment>")
    name = sys.argv[1].strip("/")
    directory = Path(__file__).resolve().parents[1] / "results" / name
    kind = Path(name).name.split("-")[0]
    summarizers = {"e1": summarize_e1, "e2": summarize_e2, "e3": summarize_e3, "e4": summarize_e4}
    if kind not in summarizers:
        sys.exit(f"summarize.py: unknown experiment {name}, expected e1, e2, e3 or e4")
    if not directory.is_dir():
        sys.exit(f"summarize.py: {directory} does not exist")
    runs = load(directory)
    if not runs:
        sys.exit(f"summarize.py: no results in {directory}")
    md, header, rows = summarizers[kind](runs)
    (directory / "summary.md").write_text(md)
    with open(directory / "summary.csv", "w", newline="") as f:
        writer = csv.writer(f)
        writer.writerow(header)
        writer.writerows([["" if cell == "–" else cell for cell in row] for row in rows])
    print(f"wrote {directory / 'summary.md'} and {directory / 'summary.csv'}")


if __name__ == "__main__":
    main()
