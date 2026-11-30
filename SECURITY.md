# Security Policy

## Supported versions

Only the latest commit on `main` is supported with security fixes.

## Reporting a vulnerability

Please do **not** open a public GitHub issue for security problems.

Email the owner at **m3rashid.hussain@gmail.com** with:

- a description of the issue and its impact,
- steps or a proof of concept to reproduce it,
- affected endpoints, files, or configurations, if known.

You should receive a response within a few days. Please give us a
reasonable window to fix and disclose the issue before publishing it.

## Scope notes

- Credentials committed to the public Git **history** are treated as
  burned — rotating them is the remedy, not history rewriting.
- Self-hosted deployments must keep `SESSION_SECRET` private (the server
  refuses to start with a weak secret) and run behind TLS.
