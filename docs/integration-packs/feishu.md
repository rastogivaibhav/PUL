# Feishu PUL integration pack

Provider: `feishu`  
Maturity: `L1_generic_rest`  
Operations: `5`

Feishu (Lark) is a suite of workplace collaboration tools developed by ByteDance. It provides APIs for messaging, document collaboration, and workplace automation.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `chat.feishu.edit_message` | `write` | `L1_generic_rest` | `rest` |
| `chat.feishu.forward_message` | `write` | `L1_generic_rest` | `rest` |
| `chat.feishu.merge_forward_message` | `write` | `L1_generic_rest` | `rest` |
| `chat.feishu.reply_message` | `write` | `L1_generic_rest` | `rest` |
| `chat.feishu.send_message` | `external_write` | `L1_generic_rest` | `rest` |
