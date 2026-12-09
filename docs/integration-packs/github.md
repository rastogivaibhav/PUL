# GitHub PUL integration pack

Provider: `github`  
Maturity: `L1_generic_rest`  
Operations: `47`

The GitHub API allows you to interact with GitHub programmatically, including repository management, pull requests, issues, commits, and more.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.github.get_organization` | `read` | `L1_generic_rest` | `rest` |
| `api.github.get_user` | `read` | `L1_generic_rest` | `rest` |
| `api.github.get_user_social_accounts` | `read` | `L1_generic_rest` | `rest` |
| `api.github.list_user_organizations` | `read` | `L1_generic_rest` | `rest` |
| `api.github.search_users` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.add_collaborator` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.compare_commits` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.create_branch` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.create_commit_status` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.create_deploy_key` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.create_or_update_file` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.create_pull_request` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.create_repository` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.delete_file` | `destructive` | `L1_generic_rest` | `rest` |
| `repo.github.delete_repository` | `destructive` | `L1_generic_rest` | `rest` |
| `repo.github.fork_repository` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.get_branch` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.get_collaborator_permission` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.get_commit` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.get_commit_status` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.get_file_content` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.get_pull_request` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.get_repository` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.get_repository_languages` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.get_repository_stats` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.list_branches` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.list_collaborators` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.list_commits` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.list_contributors` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.list_deploy_keys` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.list_pull_request_commits` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.list_pull_requests` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.list_repositories` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.list_stargazers` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.merge_pull_request` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.remove_collaborator` | `destructive` | `L1_generic_rest` | `rest` |
| `repo.github.search_code` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.search_repositories` | `read` | `L1_generic_rest` | `rest` |
| `repo.github.star_repository` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.update_pull_request` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.update_pull_request_branch` | `write` | `L1_generic_rest` | `rest` |
| `repo.github.update_repository` | `write` | `L1_generic_rest` | `rest` |
| `ticket.github.add_issue_labels` | `write` | `L1_generic_rest` | `rest` |
| `ticket.github.create_issue` | `write` | `L1_generic_rest` | `rest` |
| `ticket.github.create_issue_comment` | `external_write` | `L1_generic_rest` | `rest` |
| `ticket.github.get_issue` | `read` | `L1_generic_rest` | `rest` |
| `ticket.github.list_issues` | `read` | `L1_generic_rest` | `rest` |
