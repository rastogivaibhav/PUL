# Voice sandbox acceptance experiment

Separate branch from governed banking RC.1. This workflow builds the pinned full AGS control plane, original PUL binary and PostgreSQL, connects AGS to PUL over verified loopback TLS, and uses the real read-only Revolut Business Sandbox connector. No production data, write operations or new external credentials.

The CI browser uses a virtual WebAuthn authenticator with actual cryptographic assertions, explicitly synthetic voice embeddings and deterministic conversation proposal. This isolates the authorisation-to-execution contract from model quality; actual Whisper, ECAPA and Qwen inference are validated independently in AGS voice-lab CI. The user has not enrolled their voice in this environment. This is not a human voice-authentication result.

The voice execution mode requires explicit isolated testing configuration, fresh signed action-specific evidence and normal AGS policy. It rejects missing, wrong-audience, expired, forged, wrong-user and substituted-operation proofs. A permitted account list is redacted to count and currencies; evidence, decision and receipt IDs correlate. Lockdown rejects even valid identity evidence. Replay is rejected, including after restart. The TLS proxy must record exactly one successful AGS dispatch. A separate unsigned PUL request is rejected. No raw bank data or personal biometrics are included in artifacts.

The previously accepted release workflow is unchanged. Do not deploy this experimental path or make it available to real users without human acceptance, independent spoof-resistance evaluation and reviewed security controls.
