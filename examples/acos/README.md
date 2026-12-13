# AgenticCommerceOS checkout follow-up

Use [the offline exercise](../../docs/F22_START.md) first. The following manual example assumes a verified pul executable on PATH, a fresh disposable account, a private working directory and Bash. The local runtime persists state in the user's profile. Use the same working directory in both terminals.

In the operator terminal initialise once and keep the runtime running.

~~~sh
umask 077
pul init --operator-token-file "$PWD/operator.token"
PUL_ADMIN_TOKEN_FILE="$PWD/operator.token" pul start 127.0.0.1:8080
~~~

In a second terminal register the app. Keep both token files out of version control.

~~~sh
export PUL_URL=http://127.0.0.1:8080
export PUL_ADMIN_TOKEN_FILE="$PWD/operator.token"
pul app register acos --token-file "$PWD/acos.token"
pul app grant app_acos repo.github.create_issue --approval-required
~~~

The grant changes both fields in one policy revision. The older commands are still supported. `pul app approval-required` alone does not grant access. For an existing simple policy set the approval requirement before allowing the operation to avoid an intermediate unrestricted grant. Explicit denials take precedence. Managed policies require the existing plan and apply workflow.

**Stop here for an offline test.** Without a verified named connection a write cannot enter the approval queue. Expect HTTP 403, approval_connection_required and no provider attempt. Use a fresh idempotency key after changing policy for a new proposal. Retrying the original key retrieves the original outcome.

For an authorised live environment follow the [named connection guide](../../docs/PUL_NEXT_F04_CONNECTIONS.md). Supply protected stdin from a secret manager to `pul connect github --name work --app app_acos --operations repo.github.create_issue`. This contacts GitHub to verify identity. Select github:work when proposing the issue. In the application process supply only PUL_APP_TOKEN_FILE pointing to acos.token and unset PUL_ADMIN_TOKEN_FILE. Review the [synthetic issue input](github-defect.json) before use. Approval may create a real issue. The offline example never approves a write.

Stop the server with `pul stop` in the operator terminal.
