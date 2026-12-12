# F09 staged local CLI onboarding

F09 is stacked on the F08 contract branch; not eligible for closure until F08 is merged and locally verified. No live first-read timing, release publication, or production credentials used.

## Local workflow
Build or obtain a reviewed native binary for the OS. No external DB server is required (bundled SQLite). Start and stop are local operator actions:
```
pul init --operator-token-file operator.token
# Set PUL_ADMIN_TOKEN_FILE to the protected operator.token path for operator shell.
pul start
pul status
pul doctor --json
pul app register developer --token-file app.token
pul app allow app_developer repo.github.search_code
# Pipe provider token from protected secret manager; never put token in argv.
pul connect github --name work --app app_developer
# In a separate agent shell only PUL_APP_TOKEN_FILE=app.token, never operator credential.
pul run repo.github.search_code --app app_developer --connection github:work --input @query.json
pul doctor --json --app app_developer --connection github:work
pul receipts list --app app_developer
# Operator shell:
pul stop
```

Operator and app token files use exclusive creation and Unix owner-only permissions; Windows inherits directory ACL and requires a private user directory. Tokens are not printed by registration/rotation CLI, nor accepted as credential argv flags. Existing app register/rotate commands require explicit --token-file. Start requires operator credentials and defaults to loopback; a non-loopback bind requires explicit PUL_ALLOW_NETWORK_LISTEN=true (container image opt-in, publish only to host loopback). Remote production authentication/TLS is F18; CLI requests use explicit loopback HTTP, no ambient proxy, no redirect. Credentialed provider input uses protected stdin and a five-second bounded read; inherited pipes without Go deadline support use a process-level timeout. The CLI exits on timeout and never proceeds to credential storage or provider access. Operator HTTP API still returns issued token to authorized caller by necessity; CLI writes it to file. Raw authenticated execution result is not a redacted evidence export.

Doctor defaults to local-only checks: config, runtime reachability, local DB readiness, named connection status/expiry (no refresh, no provider request). Provider check is not_run; explicit read-only pul probe is separate F08 command. Missing/expired connection and inaccessible DB are actionable; no repair or write triggered automatically. When the runtime is unavailable, doctor performs read-only offline SQLite integrity/file checks without creating a database, migrating, or recovering executions. Graceful operator-authenticated loopback stop drains in-flight requests up to 90s; interrupted effect recovery remains F03. CLI run defaults to explicit live, rejects unknown flags/unavailable modes, accepts @JSON file for sensitive inputs. Exit codes: 0 confirmed completion (or future explicit simulation), 2 invalid input, 3 auth/policy, 4 pending/in progress, 5 provider failure, 6 uncertain, 7 internal failure. Request transport loss is conservatively uncertain. Existing generic subcommands use HTTP status mapping; no blanket claim that every legacy subcommand has fully uniform exit codes.

Native CI stages Linux, macOS and Windows pure-Go binaries and runs a smoke test with runtime PATH restricted to the empty workspace (no compiler or DB server). The runner still has a compiler for build, not a separately provisioned clean user machine. No release signing/publishing, no live provider timing. T01 matrix is initial evidence only. Operator owns directory ACL on Windows. F09-T02 remains blocked until real authorized provider credentials and timed first read.
