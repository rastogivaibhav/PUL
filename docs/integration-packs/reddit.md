# Reddit PUL integration pack

Provider: `reddit`  
Maturity: `L1_generic_rest`  
Operations: `5`

The Reddit API allows you to interact with Reddit programmatically, including post management, comments, user interactions, and subreddit operations.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.reddit.get_post_comments` | `external_write` | `L1_generic_rest` | `rest` |
| `api.reddit.get_subreddit_info` | `read` | `L1_generic_rest` | `rest` |
| `api.reddit.get_subreddit_posts` | `read` | `L1_generic_rest` | `rest` |
| `api.reddit.search` | `external_write` | `L1_generic_rest` | `rest` |
| `doc.reddit.get_user_info` | `read` | `L1_generic_rest` | `rest` |
