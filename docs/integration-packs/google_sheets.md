# Google Sheets PUL integration pack

Provider: `google_sheets`  
Maturity: `L1_generic_rest`  
Operations: `5`

The Google Sheets API is a RESTful API that allows programmatic access to spreadsheet data and formatting. It supports CRUD operations, formulas, charts, and collaboration features.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.google_sheets.spreadsheet_create` | `write` | `L1_generic_rest` | `rest` |
| `api.google_sheets.values_append` | `write` | `L1_generic_rest` | `rest` |
| `api.google_sheets.values_batch_update` | `write` | `L1_generic_rest` | `rest` |
| `api.google_sheets.values_get` | `read` | `L1_generic_rest` | `rest` |
| `api.google_sheets.values_update` | `write` | `L1_generic_rest` | `rest` |
