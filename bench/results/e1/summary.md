# E1 summary

Mean ± sample standard deviation over repeats. Runs: worker 5, k6 5, vegeta 5.

| Metric | worker | k6 | vegeta |
|---|---|---|---|
| actualRps | 1000 ± 0 | 1000.02 ± 0.007 | 1000 ± 0 |
| server.windowRps | 1000.007 ± 0.009 | 1000.007 ± 0.009 | 1000.003 ± 0.008 |
| server.totalRequests | 60000 ± 0 | 60001.2 ± 0.447 | 60000 ± 0 |
| latencyMs p50 | 10.357 ± 0.004 | 10.682 ± 0.192 | 10.464 ± 0.007 |
| latencyMs p95 | 10.885 ± 0.01 | 11.216 ± 0.003 | 10.868 ± 0.014 |
| latencyMs p99 | 11.11 ± 0.005 | 11.402 ± 0.015 | 11.185 ± 0.006 |
| errorRate | 0 ± 0 | 0 ± 0 | 0 ± 0 |
| cpu.attackMsPerRequest | 0.087 ± 0 | 0.176 ± 0 | 0.101 ± 0.001 |
| cpu.msPerRequest | 0.087 ± 0 | 0.176 ± 0 | 0.105 ± 0.001 |
| memoryPeakMiB | 7.73 ± 0.088 | 47.749 ± 0.85 | 18.409 ± 0.177 |
| server.cpuUsageSeconds | 7.595 ± 0.028 | 10.164 ± 0.068 | 7.707 ± 0.049 |
| droppedIterations (k6, mean) | – | 0 | – |
| lateCount (worker, mean) | 0 | – | – |
