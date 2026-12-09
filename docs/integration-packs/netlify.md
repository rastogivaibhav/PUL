# Netlify PUL integration pack

Provider: `netlify`  
Maturity: `L1_generic_rest`  
Operations: `17`

Netlify is a cloud hosting platform for web applications and static sites with continuous deployment, forms, and serverless functions.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.netlify.create_build_hook` | `write` | `L1_generic_rest` | `rest` |
| `api.netlify.delete_deploy_key` | `destructive` | `L1_generic_rest` | `rest` |
| `api.netlify.delete_site` | `destructive` | `L1_generic_rest` | `rest` |
| `api.netlify.get_account_by_id` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.get_accounts` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.get_deploy` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.get_deploy_key` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.get_env_variables` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.get_site` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.get_site_deploy` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.get_sites` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.list_deploy_keys` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.list_deploys` | `read` | `L1_generic_rest` | `rest` |
| `api.netlify.update_site` | `write` | `L1_generic_rest` | `rest` |
| `repo.netlify.create_deploy_key` | `write` | `L1_generic_rest` | `rest` |
| `repo.netlify.create_site` | `write` | `L1_generic_rest` | `rest` |
| `repo.netlify.trigger_build_hook` | `write` | `L1_generic_rest` | `rest` |
