# Microsoft Calendar PUL integration pack

Provider: `microsoft_calendar`  
Maturity: `L1_generic_rest`  
Operations: `22`

The Microsoft Graph Calendar API enables access to Microsoft Calendar data including events, calendars, and scheduling. This integration allows reading and managing calendar content on behalf of the user.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `calendar.microsoft_calendar.accept_event` | `external_write` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.create_calendar` | `write` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.create_event` | `write` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.create_event_default` | `write` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.delete_calendar` | `destructive` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.delta_events` | `destructive` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.dismiss_reminder` | `write` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.forward_event` | `external_write` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.get_calendar` | `read` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.get_event` | `read` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.get_schedule` | `read` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.list_calendar_view` | `read` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.list_calendars` | `read` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.list_events` | `read` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.list_instances` | `read` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.snooze_reminder` | `external_write` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.tentatively_accept_event` | `external_write` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.update_calendar` | `write` | `L1_generic_rest` | `rest` |
| `calendar.microsoft_calendar.update_event` | `write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_calendar.delete_event` | `destructive` | `L1_generic_rest` | `rest` |
| `email.microsoft_calendar.list_all_events` | `read` | `L1_generic_rest` | `rest` |
| `email.microsoft_calendar.permanent_delete_event` | `destructive` | `L1_generic_rest` | `rest` |
