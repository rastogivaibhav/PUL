# Cognito Forms PUL integration pack

Provider: `cognito_forms`  
Maturity: `L1_generic_rest`  
Operations: `5`

Cognito Forms is a powerful online form builder that allows users to create custom forms, collect data, and automatically process payments. The tool supports complex field types, conditional logic, calculated fields, file uploads, and multiple integration options.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.cognito_forms.delete_form_entry` | `destructive` | `L1_generic_rest` | `rest` |
| `api.cognito_forms.get_form_entry` | `read` | `L1_generic_rest` | `rest` |
| `api.cognito_forms.get_forms` | `read` | `L1_generic_rest` | `rest` |
| `api.cognito_forms.patch_form_entry` | `write` | `L1_generic_rest` | `rest` |
| `api.cognito_forms.post_form_entries` | `external_write` | `L1_generic_rest` | `rest` |
