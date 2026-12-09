# Slack PUL integration pack

Provider: `slack`  
Maturity: `L1_generic_rest`  
Operations: `42`

Slack is a team communication and collaboration tool. This API allows you to interact with Slack in two ways: as a bot for automated tasks and workflows, or as a user to perform actions on behalf of a real Slack user. Whether you're building chatbots, automating workflows, or integrating Slack with other tools, this API provides the flexibility to suit your needs.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `chat.slack.bookmarks_add` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.bookmarks_edit` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.bookmarks_list` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.bookmarks_remove` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.slack.chat_delete` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.slack.chat_delete_scheduled_message` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.slack.chat_post_ephemeral` | `external_write` | `L1_generic_rest` | `rest` |
| `chat.slack.chat_post_message` | `external_write` | `L1_generic_rest` | `rest` |
| `chat.slack.chat_schedule_message` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.chat_scheduled_messages_list` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.chat_update` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_archive` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_close` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_create` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_history` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_info` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_list` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_members` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_open` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_rename` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_replies` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_set_purpose` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_set_topic` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.conversations_unarchive` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.emoji_list` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.pins_add` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.pins_list` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.pins_remove` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.slack.reactions_add` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.reactions_get` | `external_write` | `L1_generic_rest` | `rest` |
| `chat.slack.reactions_list` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.reactions_remove` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.slack.reminders_info` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.reminders_list` | `write` | `L1_generic_rest` | `rest` |
| `chat.slack.search_all` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.search_files` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.search_messages` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.users_conversations` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.users_get_presence` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.users_info` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.users_list` | `read` | `L1_generic_rest` | `rest` |
| `chat.slack.users_set_presence` | `write` | `L1_generic_rest` | `rest` |
