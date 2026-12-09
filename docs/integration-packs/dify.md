# Dify PUL integration pack

Provider: `dify`  
Maturity: `L1_generic_rest`  
Operations: `7`

Dify API for managing AI-driven tasks and workflows.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.dify.stop_response` | `write` | `L1_generic_rest` | `rest` |
| `chat.dify.delete_conversation` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.dify.get_conversation_list` | `read` | `L1_generic_rest` | `rest` |
| `chat.dify.get_messages` | `read` | `L1_generic_rest` | `rest` |
| `chat.dify.send_chat_message` | `external_write` | `L1_generic_rest` | `rest` |
| `chat.dify.send_feedback` | `external_write` | `L1_generic_rest` | `rest` |
| `chat.dify.update_conversation_name` | `write` | `L1_generic_rest` | `rest` |
