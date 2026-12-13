# F18 — remote MCP gateway

Acceptance-first candidate. Separate HTTPS-only MCP listener; local runtime remains loopback. Scoped application bearer authentication, exact host, no cross-origin browser requests, strict JSON, no admin/provider credentials. Stateful 2025-11-25 protocol with application and token-generation-bound leases; newer sessionless revision is separately qualified later. Bounded process-local admission; no distributed rate limiting or OAuth issuer claim. All existing F17 gates plus remote gate are required. External real-client and deployment TLS qualification separate.
