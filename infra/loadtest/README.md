# Load tests

[k6](https://k6.io) scenarios for the API: `browse` (authenticated read mix),
`submitResponse` (anonymous form submits) and, when `AGENT_ID` is set,
`agentAsk` (concurrent run creation + polling, 50 VUs by default). Thresholds
are the gate: `http_req_failed < 1%`, p95 < 300 ms for reads, p95 < 500 ms for
submits.

## Run against the e2e stack

```bash
docker compose -f docker-compose.test.yml up -d --wait
docker run --rm -i --network bizmate-test --add-host bizmate.test:172.28.0.100 \
  -e BASE_URL=https://bizmate.test -e K6_INSECURE_SKIP_TLS_VERIFY=true \
  grafana/k6 run - < infra/loadtest/bizmate.js
```

`K6_INSECURE_SKIP_TLS_VERIFY` is needed because the e2e stack serves Caddy's
internal CA. The script logs in as a seeded account (`EMAIL`/`PASSWORD`, defaults
`e2e-owner@bizmate.test` / `password123`), creates a throwaway form in its first
workspace, drives the load and deletes the form afterwards.

## Run against a local dev stack

`make up` then:

```bash
k6 run -e BASE_URL=http://localhost:4000 infra/loadtest/bizmate.js
```

Raise `RATE_LIMIT_MAX` first: the public submit endpoint throttles 60 responses
per minute per form and IP, which a load test blows through.

## What to watch

The public submit endpoint throttles 60 responses per minute per form and IP,
so the submit scenario reports 429s as expected and tracks the accepts in
`form_submits_accepted`; raise `RATE_LIMIT_MAX` (and the form limiter in
`apis/forms/main.go`) if you need to measure accepted throughput instead of
throttle behavior.

While it runs, watch the API metrics endpoint (`/metrics` on the backend) and
`pg_stat_activity`, or the failure modes it is meant to catch - pool
exhaustion, the activity-log channel, in-memory sorts - show up as rising
`http_req_duration` and failed checks before they page anyone.
