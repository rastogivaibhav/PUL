# Microsoft Outlook PUL integration pack

Provider: `microsoft_outlook`  
Maturity: `L1_generic_rest`  
Operations: `24`

The Microsoft Graph Outlook API enables access to Microsoft Outlook data including emails, folders, contacts, and mail settings. This integration allows reading and managing Outlook content on behalf of the user.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `email.microsoft_outlook.copy_mail_folder` | `destructive` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.copy_message` | `destructive` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.create_child_folder` | `write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.create_draft_message` | `external_write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.create_forward` | `external_write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.create_mail_folder` | `write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.create_message_in_folder` | `write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.create_reply` | `external_write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.create_reply_all` | `external_write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.delete_mail_folder` | `destructive` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.delete_message` | `destructive` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.delta_mail_folders` | `destructive` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.forward` | `external_write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.get_mail_folder` | `read` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.get_message` | `external_write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.list_child_folders` | `read` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.list_mail_folders` | `read` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.list_messages` | `read` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.list_messages_in_folder` | `read` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.permanent_delete` | `destructive` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.reply` | `external_write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.reply_all` | `external_write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.send` | `external_write` | `L1_generic_rest` | `rest` |
| `email.microsoft_outlook.update_mail_folder` | `write` | `L1_generic_rest` | `rest` |
