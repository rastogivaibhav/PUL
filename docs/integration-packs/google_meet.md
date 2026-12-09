# Google Meet PUL integration pack

Provider: `google_meet`  
Maturity: `L1_generic_rest`  
Operations: `10`

The Google Meet API allows developers to access and manage Google Meet resources programmatically. It provides information about meetings, participants, and recordings through RESTful HTTP calls including listing conference records, participants, and meeting spaces.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.google_meet.conference_records_get` | `read` | `L1_generic_rest` | `rest` |
| `api.google_meet.conference_records_list` | `read` | `L1_generic_rest` | `rest` |
| `api.google_meet.participant_sessions_list` | `read` | `L1_generic_rest` | `rest` |
| `api.google_meet.participants_get` | `read` | `L1_generic_rest` | `rest` |
| `api.google_meet.participants_list` | `read` | `L1_generic_rest` | `rest` |
| `api.google_meet.recordings_list` | `read` | `L1_generic_rest` | `rest` |
| `api.google_meet.spaces_configure_smart_notes` | `write` | `L1_generic_rest` | `rest` |
| `api.google_meet.spaces_create` | `write` | `L1_generic_rest` | `rest` |
| `api.google_meet.spaces_get` | `read` | `L1_generic_rest` | `rest` |
| `doc.google_meet.recordings_get` | `read` | `L1_generic_rest` | `rest` |
