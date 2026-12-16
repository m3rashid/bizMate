# Agent principals - release checklist

## Before deploying

- [ ] Migrations applied in order (`make migrate-up`): agents core, run events, credits, schedules, OAuth, rate limits, background policy, tool calls, elicitation answers, OAuth token resource.
- [ ] `AGENTS_ENABLED` is the value you want (global kill switch; each workspace must also enable agents).
- [ ] `MCP_BASE_URL` and `OAUTH_SERVER_ISSUER_URL` are the public URLs (they are advertised in metadata and bound into tokens).
- [ ] `MCP_SESSION_SECRET` set on every API instance (signed MCP session ids); rotate only by forcing clients to reconnect.
- [ ] `AGENT_API_KEY`, `AGENT_MODEL` and `AGENT_MODEL_PROVIDER` configured for the worker.
- [ ] `AGENT_QUEUE_ENABLED=true`, `AGENT_JOBS_QUEUE_URL` and a redrive policy for `agent-jobs` (the worker requires the queue).
- [ ] `cmd/agent-worker` is deployed next to `cmd/api` (retention, schedules, reaper and reconcile run there).
- [ ] `RETENTION_ENABLED` matches the deployment: hosted on, self-hosted off unless the operator opts in.
- [ ] `AGENT_METERING_ENABLED` matches the deployment (off for self-hosted bring-your-own-key).

## Verification after deploy

- [ ] Create an agent, run a read prompt, see the streamed events.
- [ ] Propose a write, approve it from the inbox, undo it within 24h.
- [ ] Connect an MCP client through the consent screen, call a read tool, revoke it and confirm the next call is 401.
- [ ] Rate limit: burst a connection until 429 with `Retry-After`.
- [ ] Budget: exhaust an allowance, confirm the 80%/100% warnings and the exhaustion message.
- [ ] Retention dry run (`RETENTION_ENABLED` off, `retention.Run` with `DryRun`) reports counts without deleting.

## Test suites

- [ ] `go test ./...` (integration tests need `TEST_POSTGRES_URI` and `TEST_MONGO_URI`; CI sets both).
- [ ] `cd web && npm test` (Vitest).
- [ ] `make e2e` against the docker stack (Playwright; not in CI).
- [ ] Load: `infra/loadtest/bizmate.js`; set `AGENT_ID` to add the concurrent agent-run scenario.

## Rollback

- [ ] Disable the workspace agent policy first: runs stop at the next step and MCP calls are denied.
- [ ] `AGENTS_ENABLED=false` stops new agent work everywhere.
- [ ] Only then revert migrations in reverse order; run, action and ledger data are preserved by the down paths.
