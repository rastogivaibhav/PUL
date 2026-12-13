# F21 — federated PUL runtimes

Verified F20 main: 3c0dd88fc9e2524e845a83fde4a3b692d2922868; post-merge acceptance 49128846014 (15/15), regression 49128845770. Inherited F17–F19 workflows passed. Gitleaks zero matches, 205 reachable commits and 1,005 unique blobs; heuristic findings remain reviewed candidates, not certification.

Initial scope: signed, challenge-bound peer capability discovery only. Independent Ed25519 identity, operator-pinned peer keys and HTTPS origins, per-peer explicit export allowlists, expiry and revocation. No advertised capability constitutes permission to execute. No external effects, provider credentials, app tokens, approval IDs or input data cross the federation discovery boundary. Reuse guarded outbound HTTPS and the existing operation descriptor digest. No changes to F00–F20 execution or policy. Subsequent slices must integrate delegated execution with both local policy boundaries and durable intent, idempotency and signed evidence. No remote dispatch until those gates exist. Separate TLS listener must not expose existing runtime/admin APIs.

Repository source documents reviewed: docs/ARCHITECTURE.md, docs/GA_PLAN.md, docs/SECURITY_BASELINE.md, docs/PUL_NEXT_F05_POLICY.md, docs/PUL_NEXT_F18_REMOTE_MCP.md and current connector, dispatch, outbound and signing code. SPEC.md and MASTER-PROMPT.md are not present in the verified main tree; current roadmap and user-supplied requirements govern this slice.

## Discovery-only operator profile

Generate distinct runtime identities using `pul federation keygen identity.key identity.pub`; exchange the public key and printed SHA-256 identifier out of band. Never reuse evidence signing keys or another runtime identity. Use a private peers JSON file with this exact field order (insignificant whitespace allowed):

```json
[{"id":"sha256:<peer-public-key-digest>","publicKey":"<raw-unpadded-base64-ed25519-public-key>","endpoint":"https://peer.example.com","expires":2000000000,"exports":["repo.github.search_code"]}]
```

Replace all placeholders, including the example Unix expiry. Each peer receives only the explicitly allowed native operation descriptors, not authorization. Empty exports are allowed. Origins must be fixed lowercase public HTTPS DNS on default port 443 with no path/query/userinfo. Reuse guarded outbound TLS, DNS pinning, redirect and proxy rejection. No trust on first use or transitive discovery.

Set PUL_FEDERATION_CONFIG_FILE to a private regular JSON file with absolute paths and this exact field order:

```json
{"listen":"0.0.0.0:443","authority":"node.example.com","keyFile":"/private/identity.key","peersFile":"/private/peers.json","tlsCert":"/private/server.pem","tlsKey":"/private/server.key"}
```

Start the existing runtime with its loopback admin listener and encrypted vault. A separate explicit TLS listener exposes only POST /v1/federation/discover. Reuse existing certificate validation/refresh and TCP admission; no public REST/MCP/admin routes on this listener. External DNS, certificate/CA provisioning, network firewalls and multi-host qualification remain infrastructure requirements. Use an unprivileged service account and suitable port mapping. TLS >=1.2; forwarded headers do not establish TLS.

Local operator commands: `pul federation identity`, `pul federation discover <peer-id>`, `pul federation revoke <peer-id>`. Require existing operator credentials and actual loopback connection. Discovery binds issuer, audience, random 256-bit challenge, exact request digest, 30-second validity and signed versioned capabilities. Success means fresh authenticated discovery reachability, not provider health or execution authority. Bounded process-local replay cache, rate and concurrent admission; replay state is not durable across restart. No provider/app tokens, connection names, inputs or outputs in the discovery protocol.

Trust registration is startup-only. Local revocation immediately blocks the peer and persists a runtime/peer-scoped tombstone in the existing encrypted vault; stale configuration cannot re-enable a successfully revoked identity on restart. A persistence failure blocks the peer in memory and explicitly requires retry or configuration removal before restart. No un-revoke endpoint, rollback-resistant vault or compromised-host guarantee. Explicit re-enrollment requires a new identity. Already admitted metadata responses may complete. Clock synchronization is required. No remote execution, cross-runtime receipt chaining, provider effects or durable execution replay claims yet.

## Sprint 2 foundation — signed delegation intent (not executable)

The federation package now signs a distinct domain-separated delegation envelope binding the source identity and app, destination runtime and locally mapped app, exact native operation descriptor digest, named destination connection, environment, canonical input digest, stable intent and 30-second freshness. Receiver preparation requires a current trusted peer, exact locally supplied route and registry descriptor, and a matching per-peer export. Discovery alone grants no execution. The prepared normal execution request contains no propagated app token, provider credential or claimed human identity. Its derived idempotency key is stable across renewed signatures and changed input so the existing durable per-app store can reject conflicting fingerprints. This slice does not consume, persist or dispatch intents; it does not expose an execution endpoint or provide end-to-end replay protection. Before enabling dispatch, implement source policy/approval and durable outgoing intent, recipient route persistence and immutability across app remapping, recipient policy/approval, trust revalidation at dispatch and delayed approval, credential generation binding, receipt linkage and uncertain outcome handling. No automatic rerouting or retry. Local source and destination operators must approve their respective mappings. Current verification of preparation is not proof of runtime execution or distributed exactly-once effects.
