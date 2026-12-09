# OneSignal PUL integration pack

Provider: `onesignal`  
Maturity: `L1_generic_rest`  
Operations: `5`

OneSignal is a comprehensive customer engagement solution that provides push notifications, in-app messaging, email, and SMS services. This integration enables managing and sending cross-platform notifications, tracking user engagement, and accessing notification analytics.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.onesignal.add_device` | `write` | `L1_generic_rest` | `rest` |
| `api.onesignal.edit_device` | `write` | `L1_generic_rest` | `rest` |
| `chat.onesignal.create_push_notification` | `external_write` | `L1_generic_rest` | `rest` |
| `email.onesignal.create_subscription_by_alias` | `write` | `L1_generic_rest` | `rest` |
| `email.onesignal.view_messages` | `read` | `L1_generic_rest` | `rest` |
