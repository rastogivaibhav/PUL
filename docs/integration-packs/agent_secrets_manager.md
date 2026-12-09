# Agent Secrets Manager PUL integration pack

Provider: `agent_secrets_manager`  
Maturity: `L0_catalog_imported`  
Operations: `5`

The Agent Secrets Manager allows you to store and retrieve secrets. For example, you can store username/password for a website login credential, or a secret API key for a user.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.agent_secrets_manager.create_credential_for_domain` | `write` | `L0_catalog_imported` | `connector` |
| `api.agent_secrets_manager.delete_credential_for_domain` | `destructive` | `L0_catalog_imported` | `connector` |
| `api.agent_secrets_manager.get_credential_for_domain` | `read` | `L0_catalog_imported` | `connector` |
| `api.agent_secrets_manager.list_credentials` | `read` | `L0_catalog_imported` | `connector` |
| `api.agent_secrets_manager.update_credential_for_domain` | `write` | `L0_catalog_imported` | `connector` |
