# E2 summary

A step passes (A) when status is COMPLETED (runs without a status count as COMPLETED), windowRps >= 0.99 * targetRps, errors == 0 and, for k6, droppedIterations == 0. A step passes (B) when it passes (A) and its latencyMs p99 is at most twice the same generator's latencyMs p99 at 1000 RPS (– without a 1000 RPS run), since the test server has a fixed 10 ms delay and spare CPU, so latency far above that is distortion on the generator side. lateCount is shown but is not part of either criterion. windowRps is the mean of server.perSecond over the inner seconds 1..duration-1, the requests that reached the test server during the planned test time; actualRps (total / duration) does not show requests sent after the planned end.

| generator | targetRps | status | elapsedSeconds | windowRps | windowRps/target | actualRps | errorRate | latencyMs p99 | cpu.attackMsPerRequest | memoryPeakMiB | server.cpuUsageSeconds | lateCount | droppedIterations | passes (A) | passes (B) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| worker | 1000 | – | – | 1000.017 | 1 | 1000 | 0 | 11.107 | 0.087 | 8.094 | 7.598 | 0 | – | yes | yes |
| worker | 2000 | – | – | 1999.983 | 1 | 2000 | 0 | 11.247 | 0.072 | 12.172 | 14.037 | 0 | – | yes | yes |
| worker | 3000 | COMPLETED | 60.042 | 3000 | 1 | 3000 | 0 | 11.381 | 0.067 | 14.805 | 20.546 | 0 | – | yes | yes |
| worker | 4000 | – | – | 4000.034 | 1 | 4000 | 0 | 12.328 | 0.063 | 21.684 | 24.833 | 0 | – | yes | yes |
| worker | 5000 | COMPLETED | 60.062 | 5000.034 | 1 | 5000 | 0 | 14.012 | 0.057 | 39.332 | 30.986 | 48 | – | yes | yes |
| worker | 6000 | COMPLETED | 60.09 | 5999.966 | 1 | 6000 | 0 | 25.787 | 0.056 | 75.742 | 34.963 | 979 | – | yes | no |
| worker | 7000 | COMPLETED | 60.141 | 7010.237 | 1.001 | 7000 | 0 | 133.172 | 0.062 | 166.332 | 36.794 | 6961 | – | yes | no |
| worker | 8000 | COMPLETED | 60.209 | 8023.237 | 1.003 | 8000 | 0 | 357.567 | 0.065 | 316.305 | 41.403 | 15747 | – | yes | no |
| k6 | 1000 | – | – | 1000 | 1 | 1000.017 | 0 | 11.393 | 0.176 | 48.414 | 10.122 | – | 0 | yes | yes |
| k6 | 2000 | – | – | 1999.966 | 1 | 2000.017 | 0 | 13.556 | 0.141 | 61.145 | 18.51 | – | 0 | yes | yes |
| k6 | 3000 | COMPLETED | 60.538 | 2999.695 | 1 | 2999.733 | 0 | 23.4 | 0.114 | 74.348 | 23.921 | – | 17 | no | no |
| k6 | 4000 | – | – | 3968.119 | 0.992 | 3967.517 | 0 | 54.846 | 0.124 | 127.293 | 26.317 | – | 1950 | no | no |
| k6 | 5000 | COMPLETED | 60.56 | 4858.949 | 0.972 | 4857.067 | 0 | 68.679 | 0.124 | 155.402 | 29.113 | – | 8574 | no | no |
| k6 | 6000 | COMPLETED | 60.633 | 5714.475 | 0.952 | 5706.183 | 0 | 81.097 | 0.125 | 163.215 | 33.885 | – | 17631 | no | no |
| k6 | 7000 | COMPLETED | 60.81 | 6550.729 | 0.936 | 6547.267 | 0 | 92.445 | 0.121 | 226.652 | 36.25 | – | 27080 | no | no |
| k6 | 8000 | COMPLETED | 60.642 | 7260.712 | 0.908 | 7244.75 | 0 | 138.006 | 0.129 | 272.93 | 43.582 | – | 45309 | no | no |
| vegeta | 1000 | – | – | 1000 | 1 | 1000 | 0 | 11.217 | 0.101 | 18.512 | 7.717 | – | – | yes | yes |
| vegeta | 2000 | – | – | 2000.017 | 1 | 2000 | 0 | 11.274 | 0.085 | 29.684 | 15.25 | – | – | yes | yes |
| vegeta | 3000 | COMPLETED | 60.19 | 3000.034 | 1 | 2999.983 | 0 | 12.737 | 0.081 | 42.25 | 22.307 | – | – | yes | yes |
| vegeta | 4000 | – | – | 4000.034 | 1 | 3999.983 | 0 | 13.315 | 0.071 | 51.152 | 26.544 | – | – | yes | yes |
| vegeta | 5000 | COMPLETED | 60.2 | 5000.068 | 1 | 4999.95 | 0 | 18.731 | 0.069 | 86.406 | 32.313 | – | – | yes | yes |
| vegeta | 6000 | COMPLETED | 60.324 | 6020.475 | 1.003 | 6000.033 | 0 | 1181.725 | 0.08 | 464.648 | 34.94 | – | – | yes | no |
| vegeta | 7000 | COMPLETED | 60.409 | 7067.034 | 1.01 | 7000.017 | 0 | 1429.205 | 0.077 | 579.848 | 37.746 | – | – | yes | no |
| vegeta | 8000 | COMPLETED | 60.376 | 8071.373 | 1.009 | 7999.967 | 0 | 1719.255 | 0.079 | 647.395 | 44.71 | – | – | yes | no |

## Highest passing rate

| generator | targetRps (A) | targetRps (B) |
|---|---|---|
| worker | 8000 | 5000 |
| k6 | 2000 | 2000 |
| vegeta | 8000 | 5000 |
