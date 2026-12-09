# Ultra Msg PUL integration pack

Provider: `ultra_msg`  
Maturity: `L1_generic_rest`  
Operations: `5`

Ultra Msg is a WhatsApp API service that allows users to send and receive WhatsApp messages, manage contacts and groups, and automate WhatsApp workflows. This integration allows you to programmatically send text, pictures, documents and other media types of messages through WhatsApp.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.ultra_msg.get_all_groups` | `read` | `L1_generic_rest` | `rest` |
| `api.ultra_msg.get_contacts` | `read` | `L1_generic_rest` | `rest` |
| `api.ultra_msg.get_group_ids` | `read` | `L1_generic_rest` | `rest` |
| `chat.ultra_msg.get_messages_by_status` | `read` | `L1_generic_rest` | `rest` |
| `chat.ultra_msg.send_chat_message` | `external_write` | `L1_generic_rest` | `rest` |
