# GitLab PUL integration pack

Provider: `gitlab`  
Maturity: `L1_generic_rest`  
Operations: `16`

The GitLab API allows you to interact with GitLab programmatically, including repository management, merge requests, issues, commits, pipelines, and more.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.gitlab.archive_project` | `write` | `L1_generic_rest` | `rest` |
| `api.gitlab.create_project` | `write` | `L1_generic_rest` | `rest` |
| `api.gitlab.delete_project` | `destructive` | `L1_generic_rest` | `rest` |
| `api.gitlab.get_current_user` | `read` | `L1_generic_rest` | `rest` |
| `api.gitlab.get_project` | `read` | `L1_generic_rest` | `rest` |
| `api.gitlab.get_user_by_id` | `read` | `L1_generic_rest` | `rest` |
| `api.gitlab.get_user_by_username` | `read` | `L1_generic_rest` | `rest` |
| `api.gitlab.list_user_projects` | `read` | `L1_generic_rest` | `rest` |
| `api.gitlab.restore_project` | `write` | `L1_generic_rest` | `rest` |
| `api.gitlab.unarchive_project` | `write` | `L1_generic_rest` | `rest` |
| `repo.gitlab.create_branch` | `write` | `L1_generic_rest` | `rest` |
| `repo.gitlab.create_file` | `write` | `L1_generic_rest` | `rest` |
| `repo.gitlab.get_file_content` | `read` | `L1_generic_rest` | `rest` |
| `repo.gitlab.list_branches` | `read` | `L1_generic_rest` | `rest` |
| `repo.gitlab.update_file` | `write` | `L1_generic_rest` | `rest` |
| `ticket.gitlab.list_project_issues` | `read` | `L1_generic_rest` | `rest` |
