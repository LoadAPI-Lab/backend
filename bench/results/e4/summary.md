# E4 summary

One run per number of workers, each worker runs one job of 1000 RPS. totalRequests, errors and lateCount are summed over the tests; max serviceTimeMs p99 is the highest p99 among them. windowRps is the mean of server.perSecond over the inner seconds 1..duration-1. rabbitmqCpuSeconds and redisCpuSeconds are the container CPU from just before the jobs are published until all finished events arrive.

| workers | server.windowRps | windowRps / (workers * 1000) | totalRequests | errors | lateCount | max serviceTimeMs p99 | rabbitmqCpuSeconds | redisCpuSeconds |
|---|---|---|---|---|---|---|---|---|
| 1 | 999.983 | 1 | 60000 | 0 | 0 | 11.109 | 5.361 | 0.713 |
| 2 | 2000 | 1 | 120000 | 0 | 0 | 11.242 | 6.369 | 0.663 |
| 3 | 3000 | 1 | 180000 | 0 | 0 | 11.274 | 6.49 | 0.672 |
