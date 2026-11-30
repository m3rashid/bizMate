# Repository audit remediation plan

Implement the fixes in priority order, with focused regression tests for each group.

## 1. Security and tenant isolation

1. Protect form analytics with response-read permission and verify the form belongs to the URL workspace before returning cached analysis.
2. Scope role assignments to an active workspace member and a role in that workspace. Add database constraints where possible, after checking for invalid existing rows.
3. Correct permission object IDs and enforce scoped grants against the requested object. Reject or fail closed on object-specific grants until a check supports them.
4. Scope invite revocation by invite and workspace IDs; return not found when no row is deleted.
5. Protect cookie-authenticated writes with a CSRF origin/token check. Set cookie attributes explicitly and consistently on set/expire.
6. Neutralize spreadsheet formula-leading CSV headers and values before writing rows.
7. Apply participant/private visibility checks to single-event lookups, matching calendar list behavior.
8. Enforce one-response forms atomically with a MongoDB uniqueness guard that preserves anonymous and multiple-response behavior. Reconcile existing data and setting changes before enabling the index.
15. Configure credentialed CORS from the deployment frontend origin rather than a hard-coded production URL; share the configured origin with CSRF validation.

## 2. Correctness and write reliability

9. Make every workspace-creation failure roll back and return an internal error, not the rollback result.
10. Create calendar events and their creator-participant row in one transaction.
11. Convert zero-based UI months to the API’s 1–12 numbering for month and day requests.
12. Recompute the requested week when navigating; keep client and API week/year conventions aligned at year boundaries.
13. Traverse nested form elements in both analytics and response-table parsing.
14. Require valid select/radio options when saving form metadata and safely handle malformed legacy data in analytics.

## 3. Deployment and performance

16. Configure Fiber to trust only the actual Caddy proxy and use the resulting client IP for rate limiting; test spoofed forwarded headers.
17. Add MongoDB compound indexes for response filters, standardize active/deleted filtering, and use cursors/aggregation for analytics and exports to bound memory.
18. Use context-aware HTML escaping for user-controlled email content, including attribute values such as invitation links.

## 4. Cleanup

19. Remove unused Redis wiring, its dependency/configuration and commented Compose service; remove the unused PostgreSQL driver import/dependency and tidy Go modules.
20. Point web Prettier scripts at the root ignore file so generated Next.js output stays excluded.

## Verification and rollout

- Add focused Go, Vitest, PostgreSQL integration, and MongoDB concurrency/index tests.
- Check existing PostgreSQL role assignments and MongoDB response duplicates before applying constraints or unique indexes.
- Run `go test ./...`, `go vet ./...`, and web tests, lint, format, and build with the declared Node version.
