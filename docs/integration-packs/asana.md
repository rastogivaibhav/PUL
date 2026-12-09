# ASANA PUL integration pack

Provider: `asana`  
Maturity: `L1_generic_rest`  
Operations: `6`

Integration with ASANA Support API to manage users, tickets, and organizations.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.asana.create_task` | `write` | `L1_generic_rest` | `rest` |
| `api.asana.delete_task` | `destructive` | `L1_generic_rest` | `rest` |
| `api.asana.get_tasks_from_user_task_list` | `read` | `L1_generic_rest` | `rest` |
| `api.asana.get_user` | `read` | `L1_generic_rest` | `rest` |
| `api.asana.get_user_task_list` | `read` | `L1_generic_rest` | `rest` |
| `api.asana.list_users` | `read` | `L1_generic_rest` | `rest` |
