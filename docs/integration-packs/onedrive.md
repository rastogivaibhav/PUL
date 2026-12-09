# OneDrive PUL integration pack

Provider: `onedrive`  
Maturity: `L1_generic_rest`  
Operations: `22`

The Microsoft Graph OneDrive API enables access to files and folders stored in OneDrive. This integration allows reading, managing, and searching OneDrive content on behalf of the user.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `doc.onedrive.copy_drive_item` | `write` | `L1_generic_rest` | `rest` |
| `doc.onedrive.create_excel_from_csv` | `write` | `L0_catalog_imported` | `connector` |
| `doc.onedrive.create_folder` | `write` | `L1_generic_rest` | `rest` |
| `doc.onedrive.create_text_file` | `write` | `L1_generic_rest` | `rest` |
| `doc.onedrive.delete_drive_item` | `destructive` | `L1_generic_rest` | `rest` |
| `doc.onedrive.delta_drive_items` | `destructive` | `L1_generic_rest` | `rest` |
| `doc.onedrive.get_download_link` | `read` | `L1_generic_rest` | `rest` |
| `doc.onedrive.get_drive_item_by_id` | `write` | `L1_generic_rest` | `rest` |
| `doc.onedrive.get_drive_item_by_path` | `write` | `L1_generic_rest` | `rest` |
| `doc.onedrive.get_my_drive` | `read` | `L1_generic_rest` | `rest` |
| `doc.onedrive.get_root_folder` | `read` | `L1_generic_rest` | `rest` |
| `doc.onedrive.list_drive_item_children` | `read` | `L1_generic_rest` | `rest` |
| `doc.onedrive.list_drives` | `read` | `L1_generic_rest` | `rest` |
| `doc.onedrive.move_drive_item` | `write` | `L1_generic_rest` | `rest` |
| `doc.onedrive.permanent_delete_drive_item` | `destructive` | `L1_generic_rest` | `rest` |
| `doc.onedrive.read_text_file_content` | `read` | `L0_catalog_imported` | `connector` |
| `doc.onedrive.search_all_accessible_items` | `read` | `L1_generic_rest` | `rest` |
| `doc.onedrive.search_drive_items` | `read` | `L1_generic_rest` | `rest` |
| `doc.onedrive.update_drive_item` | `write` | `L1_generic_rest` | `rest` |
| `doc.onedrive.update_text_file_content` | `write` | `L1_generic_rest` | `rest` |
| `repo.onedrive.get_drive` | `read` | `L1_generic_rest` | `rest` |
| `repo.onedrive.list_drive_item_versions` | `read` | `L1_generic_rest` | `rest` |
