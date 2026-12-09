# X PUL integration pack

Provider: `x`  
Maturity: `L1_generic_rest`  
Operations: `20`

X API v2 integration for accessing posts, users, communities, trends, and social interactions. Provides programmatic access to X's global conversation with real-time data and advanced analytics.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.x.get_list_by_id` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_list_members` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_list_posts` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_post_by_id` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_post_retweets` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_posts_by_ids` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_space_by_id` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_spaces_by_creator_ids` | `write` | `L1_generic_rest` | `rest` |
| `api.x.get_spaces_by_ids` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_user_followed_lists` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_user_list_memberships` | `read` | `L1_generic_rest` | `rest` |
| `api.x.get_user_owned_lists` | `write` | `L1_generic_rest` | `rest` |
| `api.x.get_user_posts` | `read` | `L1_generic_rest` | `rest` |
| `api.x.publish_post` | `external_write` | `L1_generic_rest` | `rest` |
| `api.x.search_posts` | `read` | `L1_generic_rest` | `rest` |
| `api.x.search_spaces` | `read` | `L1_generic_rest` | `rest` |
| `doc.x.get_user_by_id` | `read` | `L1_generic_rest` | `rest` |
| `doc.x.get_user_by_username` | `read` | `L1_generic_rest` | `rest` |
| `doc.x.get_users_by_ids` | `read` | `L1_generic_rest` | `rest` |
| `doc.x.get_users_by_usernames` | `read` | `L1_generic_rest` | `rest` |
