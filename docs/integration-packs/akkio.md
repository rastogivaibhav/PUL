# Akkio PUL integration pack

Provider: `akkio`  
Maturity: `L1_generic_rest`  
Operations: `6`

Akkio is a no-code AI platform that enables businesses to build, deploy, and maintain AI solutions for predictive analytics, forecasting, and classification without requiring data science expertise.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.akkio.add_rows_to_dataset` | `write` | `L1_generic_rest` | `rest` |
| `api.akkio.create_dataset` | `write` | `L1_generic_rest` | `rest` |
| `api.akkio.delete_dataset` | `destructive` | `L1_generic_rest` | `rest` |
| `api.akkio.delete_model` | `destructive` | `L1_generic_rest` | `rest` |
| `api.akkio.list_datasets` | `read` | `L1_generic_rest` | `rest` |
| `api.akkio.list_models` | `read` | `L1_generic_rest` | `rest` |
