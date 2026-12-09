# PUL over ACI implementation notes

This increment adds one of the key differentiators against broad integration catalogues: authenticated app execution.

## Implemented in this increment

- `model.GenerateToken()` creates app tokens with `pul_` prefix.
- `model.HashToken()` stores only token hashes.
- `POST /v1/apps` returns an `AppRegistrationResponse` with a one-time token.
- `/v1/execute` validates `Authorization: Bearer <token>` or `X-PUL-App-Token`.
- The CLI sends `PUL_APP_TOKEN` as a bearer token.
- Tests verify missing token fails and valid token succeeds.

## Why this matters

PUL is not just a catalog importer or MCP surface. It is the runtime boundary between an application ecosystem and external systems. That boundary must know which app is calling and must reject unauthenticated execution before connector dispatch.
