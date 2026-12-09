# Notion PUL integration pack

Provider: `notion`  
Maturity: `L1_generic_rest`  
Operations: `8`

Notion API is a REST API to manage Notion workspaces which are collaborative environments where teams can organize work, manage projects, and store information in a highly customizable way.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.notion.get_me` | `read` | `L1_generic_rest` | `rest` |
| `api.notion.get_user` | `read` | `L1_generic_rest` | `rest` |
| `api.notion.list_users` | `read` | `L1_generic_rest` | `rest` |
| `doc.notion.create_page` | `write` | `L1_generic_rest` | `rest` |
| `doc.notion.get_page` | `read` | `L1_generic_rest` | `rest` |
| `doc.notion.restore_page` | `write` | `L1_generic_rest` | `rest` |
| `doc.notion.search_pages` | `read` | `L1_generic_rest` | `rest` |
| `doc.notion.toggle_page_archive` | `write` | `L1_generic_rest` | `rest` |
