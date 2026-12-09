# YouTube PUL integration pack

Provider: `youtube`  
Maturity: `L1_generic_rest`  
Operations: `4`

YouTube API provides access to Google's streaming video repository, allowing you to search for videos, retrieve standard feeds, and manage YouTube subscriptions and playlists.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.youtube.get_video_categories` | `read` | `L1_generic_rest` | `rest` |
| `api.youtube.get_video_details` | `read` | `L1_generic_rest` | `rest` |
| `api.youtube.rate_video` | `destructive` | `L1_generic_rest` | `rest` |
| `chat.youtube.search` | `read` | `L1_generic_rest` | `rest` |
