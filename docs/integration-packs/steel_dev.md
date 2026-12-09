# Steel.dev PUL integration pack

Provider: `steel_dev`  
Maturity: `L1_generic_rest`  
Operations: `11`

API for browser automation, web scraping, screenshot capture, and PDF generation with session management capabilities.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.steel_dev.create_session` | `write` | `L1_generic_rest` | `rest` |
| `api.steel_dev.get_session_context` | `read` | `L1_generic_rest` | `rest` |
| `api.steel_dev.get_session_details` | `read` | `L1_generic_rest` | `rest` |
| `api.steel_dev.list_sessions` | `read` | `L1_generic_rest` | `rest` |
| `api.steel_dev.release_all_sessions` | `write` | `L1_generic_rest` | `rest` |
| `api.steel_dev.release_session` | `write` | `L1_generic_rest` | `rest` |
| `calendar.steel_dev.get_session_events` | `read` | `L1_generic_rest` | `rest` |
| `doc.steel_dev.capture_screenshot` | `write` | `L1_generic_rest` | `rest` |
| `doc.steel_dev.convert_to_pdf` | `write` | `L1_generic_rest` | `rest` |
| `doc.steel_dev.get_session_live_details` | `read` | `L1_generic_rest` | `rest` |
| `doc.steel_dev.scrape_webpage` | `write` | `L1_generic_rest` | `rest` |
