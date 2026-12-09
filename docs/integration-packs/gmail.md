# Gmail PUL integration pack

Provider: `gmail`  
Maturity: `L1_generic_rest`  
Operations: `23`

The Gmail API is a RESTful API that enables sending, reading, and managing emails. This integration allows sending emails on behalf of the user.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `email.gmail.drafts_create` | `write` | `L0_catalog_imported` | `connector` |
| `email.gmail.drafts_delete` | `destructive` | `L1_generic_rest` | `rest` |
| `email.gmail.drafts_get` | `write` | `L1_generic_rest` | `rest` |
| `email.gmail.drafts_list` | `write` | `L1_generic_rest` | `rest` |
| `email.gmail.drafts_send` | `external_write` | `L1_generic_rest` | `rest` |
| `email.gmail.drafts_update` | `write` | `L0_catalog_imported` | `connector` |
| `email.gmail.labels_create` | `write` | `L1_generic_rest` | `rest` |
| `email.gmail.labels_delete` | `destructive` | `L1_generic_rest` | `rest` |
| `email.gmail.labels_get` | `read` | `L1_generic_rest` | `rest` |
| `email.gmail.labels_list` | `read` | `L1_generic_rest` | `rest` |
| `email.gmail.labels_update` | `write` | `L1_generic_rest` | `rest` |
| `email.gmail.messages_get` | `read` | `L1_generic_rest` | `rest` |
| `email.gmail.messages_list` | `read` | `L1_generic_rest` | `rest` |
| `email.gmail.messages_modify` | `write` | `L1_generic_rest` | `rest` |
| `email.gmail.messages_trash` | `write` | `L1_generic_rest` | `rest` |
| `email.gmail.messages_untrash` | `destructive` | `L1_generic_rest` | `rest` |
| `email.gmail.send_email` | `external_write` | `L0_catalog_imported` | `connector` |
| `email.gmail.threads_delete` | `destructive` | `L1_generic_rest` | `rest` |
| `email.gmail.threads_get` | `read` | `L1_generic_rest` | `rest` |
| `email.gmail.threads_list` | `read` | `L1_generic_rest` | `rest` |
| `email.gmail.threads_modify` | `write` | `L1_generic_rest` | `rest` |
| `email.gmail.threads_trash` | `write` | `L1_generic_rest` | `rest` |
| `email.gmail.threads_untrash` | `destructive` | `L1_generic_rest` | `rest` |
