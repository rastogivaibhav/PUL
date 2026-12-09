# Google Calendar PUL integration pack

Provider: `google_calendar`  
Maturity: `L1_generic_rest`  
Operations: `9`

The Google Calendar API is a RESTful API that can be accessed through explicit HTTP calls. The API exposes most of the features available in the Google Calendar Web interface.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `calendar.google_calendar.calendarlist_get` | `read` | `L1_generic_rest` | `rest` |
| `calendar.google_calendar.calendarlist_list` | `read` | `L1_generic_rest` | `rest` |
| `calendar.google_calendar.calendars_get` | `read` | `L1_generic_rest` | `rest` |
| `calendar.google_calendar.events_delete` | `destructive` | `L1_generic_rest` | `rest` |
| `calendar.google_calendar.events_get` | `read` | `L1_generic_rest` | `rest` |
| `calendar.google_calendar.events_insert` | `write` | `L1_generic_rest` | `rest` |
| `calendar.google_calendar.events_list` | `read` | `L1_generic_rest` | `rest` |
| `calendar.google_calendar.events_update` | `write` | `L1_generic_rest` | `rest` |
| `calendar.google_calendar.freebusy_query` | `write` | `L1_generic_rest` | `rest` |
