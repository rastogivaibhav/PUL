# Scrapybara PUL integration pack

Provider: `scrapybara`  
Maturity: `L1_generic_rest`  
Operations: `30`

Scrapybara is a web scraping API designed for developers. It provides a powerful, fast, and simple interface to scrape any webpage and extract structured content in real time.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.scrapybara.browser_authenticate` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.browser_get_cdp_url` | `read` | `L1_generic_rest` | `rest` |
| `api.scrapybara.browser_get_current_url` | `read` | `L1_generic_rest` | `rest` |
| `api.scrapybara.browser_modify_auth` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.browser_save_auth` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.browser_start` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.browser_stop` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.env_delete` | `destructive` | `L1_generic_rest` | `rest` |
| `api.scrapybara.env_get` | `read` | `L1_generic_rest` | `rest` |
| `api.scrapybara.env_set` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.get_instance_by_id` | `read` | `L1_generic_rest` | `rest` |
| `api.scrapybara.get_stream_url` | `read` | `L1_generic_rest` | `rest` |
| `api.scrapybara.list_all_browser_auth_states` | `read` | `L1_generic_rest` | `rest` |
| `api.scrapybara.list_all_instances` | `read` | `L1_generic_rest` | `rest` |
| `api.scrapybara.list_notebook_kernels` | `read` | `L1_generic_rest` | `rest` |
| `api.scrapybara.notebook_add_cell` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.notebook_create` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.notebook_delete` | `destructive` | `L1_generic_rest` | `rest` |
| `api.scrapybara.notebook_execute_cell` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.notebook_get` | `read` | `L1_generic_rest` | `rest` |
| `api.scrapybara.pause_instance` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.resume_instance` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.run_bash_actions` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.run_computer_actions` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.start_instance` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.stop_instance` | `write` | `L1_generic_rest` | `rest` |
| `api.scrapybara.take_screenshot` | `write` | `L1_generic_rest` | `rest` |
| `doc.scrapybara.run_edit_actions` | `write` | `L1_generic_rest` | `rest` |
| `doc.scrapybara.run_file_actions` | `write` | `L1_generic_rest` | `rest` |
| `repo.scrapybara.code_execute` | `write` | `L1_generic_rest` | `rest` |
