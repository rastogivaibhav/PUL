# Hacker News PUL integration pack

Provider: `hacker_news`  
Maturity: `L1_generic_rest`  
Operations: `5`

Hacker News is a social news website focusing on computer science and entrepreneurship, run by Y Combinator. This API allows you to fetch top stories, new stories, ask stories, show stories, and job postings from Hacker News.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.hacker_news.item_get` | `external_write` | `L1_generic_rest` | `rest` |
| `api.hacker_news.top_stories_get` | `read` | `L1_generic_rest` | `rest` |
| `api.hacker_news.user_get` | `read` | `L1_generic_rest` | `rest` |
| `api.hacker_news.user_received_get` | `external_write` | `L1_generic_rest` | `rest` |
| `api.hacker_news.user_stories_get` | `read` | `L1_generic_rest` | `rest` |
