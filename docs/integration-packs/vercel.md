# Vercel PUL integration pack

Provider: `vercel`  
Maturity: `L1_generic_rest`  
Operations: `19`

The Vercel API allows programmatic control over deployments, projects, and integrations, including GitHub repository linking and deployment management.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.vercel.add_domain_to_project` | `write` | `L1_generic_rest` | `rest` |
| `api.vercel.create_environment_variables` | `write` | `L1_generic_rest` | `rest` |
| `api.vercel.create_project` | `write` | `L1_generic_rest` | `rest` |
| `api.vercel.delete_project` | `destructive` | `L1_generic_rest` | `rest` |
| `api.vercel.deploy` | `write` | `L1_generic_rest` | `rest` |
| `api.vercel.edit_environment_variable` | `write` | `L1_generic_rest` | `rest` |
| `api.vercel.find_project_by_id_or_name` | `read` | `L1_generic_rest` | `rest` |
| `api.vercel.get_a_project_domain` | `read` | `L1_generic_rest` | `rest` |
| `api.vercel.get_deployment` | `read` | `L1_generic_rest` | `rest` |
| `api.vercel.list_deployments` | `read` | `L1_generic_rest` | `rest` |
| `api.vercel.list_projects` | `read` | `L1_generic_rest` | `rest` |
| `api.vercel.remove_domain_from_project` | `destructive` | `L1_generic_rest` | `rest` |
| `api.vercel.remove_environment_variable` | `destructive` | `L1_generic_rest` | `rest` |
| `api.vercel.retrieve_decrypted_environment_variable` | `read` | `L1_generic_rest` | `rest` |
| `api.vercel.retrieve_environment_variables` | `read` | `L1_generic_rest` | `rest` |
| `api.vercel.retrieve_project_domains` | `read` | `L1_generic_rest` | `rest` |
| `api.vercel.update_project` | `write` | `L1_generic_rest` | `rest` |
| `calendar.vercel.get_deployment_events` | `read` | `L1_generic_rest` | `rest` |
| `repo.vercel.get_url_to_install_vercel_app_in_github` | `read` | `L0_catalog_imported` | `connector` |
