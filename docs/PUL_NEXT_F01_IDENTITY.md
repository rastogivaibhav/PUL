# F01 identity contract

- Operator token accepted only in X-PUL-Admin-Token; no query authentication. Mixed operator/app credentials rejected. Admin UI requires header access and manually entered token; no URL propagation.
- Execution binds existing active application to a verified app token; unverified agent/user labels are discarded. Unknown/invalid credentials return 401 without attributed receipt. Public metadata discovery stays public until scoped MCP discovery; legacy tokenless access remains explicitly opt-in for local fixtures only.
- POST /v1/apps/{id}/rotate issues new token once; /revoke clears it and marks app revoked. Server serializes application mutations within a single runtime. No cross-instance atomic rotation or revocation of already dispatched work claimed; team mode deferred. Pending approvals for inactive apps fail current policy.
- 1 MiB JSON limit (including chunked requests) and 256 requests/second global fixed-memory admission bound. Not a distributed rate limiter; operators behind shared ingress need separate controls. Same OS identity is not isolation.
- Tests are fixtures. No live provider validation; F03 owns durable execution receipts and F05 owns approval atomicity. Preserve current Go architecture.

Default server bind is loopback; explicit addresses retain deployment flexibility. Header size, header read time and body read time are bounded in CLI server. Explicit remote deployment still requires TLS/ingress controls (F18).
