# Contract: load test

## Command

```sh
sh loadtest/run.sh
```

Needs Docker, a POSIX shell (Git Bash on Windows) and at least 2 processor cores.

| Setting | Default | Meaning |
| --- | --- | --- |
| `LOAD_SECONDS` | 600 | Length of the measurement. Below 600, the result says that it does not count for the release |

It never touches another Penny: project name `penny-load`, its own network range and volumes, no published port, and its own settings file in place
of `.env`. When it ends, also by Ctrl+C or a failure, it removes its containers and volumes.

On a real server, run the same command there. Not on one in use: it takes a whole core.

## Course

1. Build and start Penny and Postgres with the limits: core 0 for both, 256 MB and 768 MB.
2. Fill the database: one user, 10,000 links, 1 million clicks over the last 90 days.
3. **Measure**: 100 requests per second on a fixed schedule, to links in random order, with changing visitor addresses (in the header that Penny is set to
   trust) and browser names. Redirects are not followed. Then wait until the clicks are written, at most 30 seconds.
4. **Stop**: the same load again, for 20 seconds. After 10 seconds, the script stops Penny as Compose normally does, and starts it again. The program then compares.

## Output

```text
rate        100.0 per second (60000 requests in 600 s)
times       p50 … ms   p95 … ms   p99 … ms   max … ms
failures    0
clicks      60000 expected, 60000 recorded
stop        1012 answered, 1012 recorded, 3 not answered
result      PASSED
```

The figures here are examples.

| Target | Passed when |
| --- | --- |
| Rate | At least 99% of the planned requests started within 10 ms of their time. Otherwise "the computer was too busy", which is not a pass |
| Time | p95 under 20 ms |
| Failures | None: every answer is a 302 to the right destination |
| Clicks | Recorded at least 99.9% of the expected, never more. The sum of `click_count` grows by the same number |
| Stop | Recorded at least as many as answered, and at most those plus the ones not answered |

Each missed target gets its own line with the measured value. Exit code 0 only if all are met.
