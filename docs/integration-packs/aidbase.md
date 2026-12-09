# AIDBASE PUL integration pack

Provider: `aidbase`  
Maturity: `L1_generic_rest`  
Operations: `6`

Integration with Aidbase API to manage resources and workflows.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `chat.aidbase.get_all_chatbots` | `read` | `L1_generic_rest` | `rest` |
| `chat.aidbase.get_chatbot_by_id` | `read` | `L1_generic_rest` | `rest` |
| `chat.aidbase.get_chatbot_knowledge` | `read` | `L1_generic_rest` | `rest` |
| `chat.aidbase.post_chatbot_reply` | `external_write` | `L1_generic_rest` | `rest` |
| `chat.aidbase.put_chatbot_knowledge` | `write` | `L1_generic_rest` | `rest` |
| `chat.aidbase.remove_chatbot_knowledge` | `destructive` | `L1_generic_rest` | `rest` |
