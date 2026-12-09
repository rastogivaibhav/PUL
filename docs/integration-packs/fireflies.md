# Fireflies PUL integration pack

Provider: `fireflies`  
Maturity: `L1_generic_rest`  
Operations: `6`

Fireflies.ai is an AI meeting assistant that automatically records, transcribes, and analyzes your meetings. It helps teams capture and retrieve knowledge from voice conversations across all video conferencing platforms.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.fireflies.get_ai_apps_outputs` | `read` | `L1_generic_rest` | `rest` |
| `api.fireflies.get_transcript` | `read` | `L1_generic_rest` | `rest` |
| `api.fireflies.list_transcripts` | `read` | `L1_generic_rest` | `rest` |
| `api.fireflies.list_users` | `read` | `L1_generic_rest` | `rest` |
| `api.fireflies.set_user_role` | `write` | `L1_generic_rest` | `rest` |
| `doc.fireflies.get_user` | `read` | `L1_generic_rest` | `rest` |
