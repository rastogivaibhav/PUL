# Daytona.io PUL integration pack

Provider: `daytona_io`  
Maturity: `L1_generic_rest`  
Operations: `7`

Daytona provides secure and elastic infrastructure for running AI-generated code in isolated environments with sub-90ms sandbox creation time.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.daytona_io.delete_workspace` | `destructive` | `L1_generic_rest` | `rest` |
| `api.daytona_io.execute_command` | `write` | `L1_generic_rest` | `rest` |
| `api.daytona_io.get_workspace` | `read` | `L1_generic_rest` | `rest` |
| `api.daytona_io.list_workspaces` | `read` | `L1_generic_rest` | `rest` |
| `api.daytona_io.start_workspace` | `write` | `L1_generic_rest` | `rest` |
| `api.daytona_io.stop_workspace` | `write` | `L1_generic_rest` | `rest` |
| `repo.daytona_io.create_workspace` | `write` | `L1_generic_rest` | `rest` |
