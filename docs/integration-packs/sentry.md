# Sentry PUL integration pack

Provider: `sentry`  
Maturity: `L1_generic_rest`  
Operations: `8`

Sentry API integration for monitoring and error tracking, allowing you to manage issues, events, releases, and more.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.sentry.get_keys` | `read` | `L1_generic_rest` | `rest` |
| `api.sentry.get_members` | `read` | `L1_generic_rest` | `rest` |
| `api.sentry.get_releases` | `read` | `L1_generic_rest` | `rest` |
| `api.sentry.get_tags` | `read` | `L1_generic_rest` | `rest` |
| `api.sentry.get_teams` | `read` | `L1_generic_rest` | `rest` |
| `api.sentry.get_users` | `read` | `L1_generic_rest` | `rest` |
| `calendar.sentry.get_events` | `read` | `L1_generic_rest` | `rest` |
| `ticket.sentry.get_issues` | `read` | `L1_generic_rest` | `rest` |
