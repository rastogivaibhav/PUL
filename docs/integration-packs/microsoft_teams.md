# Microsoft Teams PUL integration pack

Provider: `microsoft_teams`  
Maturity: `L1_generic_rest`  
Operations: `40`

The Microsoft Graph Teams API enables access to Microsoft Teams data including teams, channels, messages, and team settings. This integration allows managing Teams content and collaboration on behalf of the user.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.microsoft_teams.add_team_member` | `write` | `L1_generic_rest` | `rest` |
| `api.microsoft_teams.archive_team` | `write` | `L1_generic_rest` | `rest` |
| `api.microsoft_teams.create_team` | `write` | `L1_generic_rest` | `rest` |
| `api.microsoft_teams.delete_team` | `destructive` | `L1_generic_rest` | `rest` |
| `api.microsoft_teams.get_team` | `read` | `L1_generic_rest` | `rest` |
| `api.microsoft_teams.list_team_members` | `read` | `L1_generic_rest` | `rest` |
| `api.microsoft_teams.remove_team_member` | `destructive` | `L1_generic_rest` | `rest` |
| `api.microsoft_teams.unarchive_team` | `write` | `L1_generic_rest` | `rest` |
| `api.microsoft_teams.update_team` | `write` | `L1_generic_rest` | `rest` |
| `api.microsoft_teams.update_team_member` | `write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.add_chat_member` | `write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.create_channel` | `write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.create_chat` | `write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.delete_channel` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.get_channel` | `read` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.get_chat_message` | `read` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.list_channel_messages` | `read` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.list_chat_members` | `read` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.list_chat_messages` | `read` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.list_joined_teams` | `read` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.list_message_replies` | `read` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.list_team_channels` | `read` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.list_user_chats` | `read` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.remove_chat_member` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.send_channel_message` | `external_write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.send_chat_message` | `external_write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.send_message_reply` | `external_write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.set_channel_message_reaction` | `write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.set_chat_message_reaction` | `write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.soft_delete_channel_message` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.soft_delete_chat_message` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.soft_delete_reply_message` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.undo_soft_delete_channel_message` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.undo_soft_delete_chat_message` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.undo_soft_delete_reply_message` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.unset_channel_message_reaction` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.unset_chat_message_reaction` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.update_channel` | `write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.update_channel_message` | `write` | `L1_generic_rest` | `rest` |
| `chat.microsoft_teams.update_chat_message` | `write` | `L1_generic_rest` | `rest` |
