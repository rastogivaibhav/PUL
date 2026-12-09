# SharePoint PUL integration pack

Provider: `sharepoint`  
Maturity: `L1_generic_rest`  
Operations: `10`

The Microsoft Graph SharePoint API enables access to SharePoint sites, lists, libraries, and files. This integration allows reading and managing SharePoint content on behalf of the user.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.sharepoint.get_site_by_id` | `read` | `L1_generic_rest` | `rest` |
| `api.sharepoint.get_site_by_path` | `read` | `L1_generic_rest` | `rest` |
| `api.sharepoint.list_subsites_for_a_site` | `read` | `L1_generic_rest` | `rest` |
| `doc.sharepoint.list_drives_for_a_site` | `read` | `L1_generic_rest` | `rest` |
| `doc.sharepoint.serach_for_items_in_a_site_drive` | `read` | `L1_generic_rest` | `rest` |
| `repo.sharepoint.create_folder_in_site_drive` | `write` | `L1_generic_rest` | `rest` |
| `repo.sharepoint.create_list_in_a_site` | `write` | `L1_generic_rest` | `rest` |
| `repo.sharepoint.delete_item_in_site_drive` | `destructive` | `L1_generic_rest` | `rest` |
| `repo.sharepoint.get_root_site` | `read` | `L1_generic_rest` | `rest` |
| `repo.sharepoint.search_for_sites` | `read` | `L1_generic_rest` | `rest` |
