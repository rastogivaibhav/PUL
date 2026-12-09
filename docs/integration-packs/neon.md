# Neon PUL integration pack

Provider: `neon`  
Maturity: `L1_generic_rest`  
Operations: `10`

Neon is a serverless Postgres database service with a generous free tier, providing instant autoscaling and automated storage optimization.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.neon.create_api_key` | `write` | `L1_generic_rest` | `rest` |
| `api.neon.create_project` | `write` | `L1_generic_rest` | `rest` |
| `api.neon.delete_project` | `destructive` | `L1_generic_rest` | `rest` |
| `api.neon.get_project` | `read` | `L1_generic_rest` | `rest` |
| `api.neon.list_api_keys` | `read` | `L1_generic_rest` | `rest` |
| `api.neon.list_operations` | `destructive` | `L1_generic_rest` | `rest` |
| `api.neon.list_projects` | `read` | `L1_generic_rest` | `rest` |
| `api.neon.list_shared_projects` | `read` | `L1_generic_rest` | `rest` |
| `api.neon.retrieve_operation_details` | `read` | `L1_generic_rest` | `rest` |
| `api.neon.revoke_api_key` | `destructive` | `L1_generic_rest` | `rest` |
