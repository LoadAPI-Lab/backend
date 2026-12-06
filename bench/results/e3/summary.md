# E3 summary

Mean ± sample standard deviation over repeats. Runs: MAX_WORKERS=10000 5, MAX_WORKERS=50 5. min server.perSecond is the lowest per-second arrival count at the test server over the inner seconds 1..duration-2.

| Metric | MAX_WORKERS=10000 | MAX_WORKERS=50 |
|---|---|---|
| responseTimeMs p50 | 11.114 ± 0.008 | 11.088 ± 0.014 |
| responseTimeMs p95 | 3578.999 ± 20.102 | 3843.286 ± 6.295 |
| responseTimeMs p99 | 4770.732 ± 10.355 | 4784.23 ± 6.972 |
| latencyMs (service time) p50 | 10.468 ± 0.007 | 10.38 ± 0.006 |
| latencyMs (service time) p95 | 3578.265 ± 19.66 | 11.05 ± 0.034 |
| latencyMs (service time) p99 | 4770.067 ± 10.494 | 11.491 ± 0.066 |
| lateCount | 86 ± 20.359 | 11608.6 ± 5.413 |
| actualRps | 1000 ± 0 | 1000 ± 0 |
| min server.perSecond | 995.8 ± 6.099 | 0 ± 0 |
