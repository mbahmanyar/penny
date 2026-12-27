# Load test

- **Date**: 2026-12-27
- **Commit**: `e271558`
- **Command**: `sh loadtest/run.sh`, with nothing else running that takes much of the processor
- **Computer**: a laptop with an Intel Core Ultra 9 285H, Windows 11 and Docker Desktop 29.5.3 (WSL 2)
- **Limits**: Penny and Postgres together on 1 processor core, with 256 MB and 768 MB of memory and no swap
- **Data**: 10,000 links and 1 million earlier clicks
- **Result**: passed

## Output

```text
rate        100.0 per second (60000 requests in 600 s)
times       p50 1.3 ms   p95 1.9 ms   p99 2.7 ms   max 16.8 ms
failures    0
clicks      60000 expected, 60000 recorded
stop        1995 answered, 1995 recorded, 5 not answered, 0 wrong answers, 0 sent again
result      PASSED
```

| Target | Measured | |
| --- | --- | --- |
| 95% of redirects under 20 ms | 1.9 ms | Passed |
| No failed redirect | 0 of 60,000 | Passed |
| Under 0.1% of clicks lost | 0 of 60,000 | Passed |
| No click of an answered visitor lost when Penny stops and starts | 0 of 1,995 | Passed |

The core of this laptop is faster than that of many small servers, so the times on a server can be longer. The same command measures
them there, but not on a server in use.

## Redirects beside large statistics

This is not part of the command above. While the test was built, redirects were measured with the same limits and data, 100 per second for
25 seconds, while others read the figures of all links over 90 days. It led to findings 18 and 19 of the [security review](security-review.md).

| At the same time | Before: failed of 2,500 | After: failed of 2,500 | After: p95 |
| --- | --- | --- | --- |
| 4 pages, again and again | 401 | 0 | 4.3 ms |
| 8 pages, again and again | 1,193 | 0 | 4.5 ms |
| 8 pages, each left after half a second | 0, but p95 was 465 ms | 0 | 22.3 ms |
| 1 CSV file of 42 MB after another | Not measured: one file stopped Penny | 0 | 29.2 ms |
| 2 such CSV files at a time | Not measured | 0 | 34.1 ms |

Known limits: beside such large files, and beside many pages that are left at once, 95% of redirects take a little longer than 20 ms on one core.
With 8 such pages at once, some of them ask to try again in a moment. A download that takes longer than 30 seconds is cut off.
