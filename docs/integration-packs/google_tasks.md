# Google Tasks PUL integration pack

Provider: `google_tasks`  
Maturity: `L1_generic_rest`  
Operations: `5`

The Google Tasks API allows managing tasks and task lists programmatically.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.google_tasks.tasklist_get` | `read` | `L1_generic_rest` | `rest` |
| `api.google_tasks.tasklist_list` | `read` | `L1_generic_rest` | `rest` |
| `api.google_tasks.tasks_delete` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.google_tasks.tasks_insert` | `write` | `L1_generic_rest` | `rest` |
| `chat.google_tasks.tasks_list` | `read` | `L1_generic_rest` | `rest` |
