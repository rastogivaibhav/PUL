# Eleven Labs PUL integration pack

Provider: `eleven_labs`  
Maturity: `L1_generic_rest`  
Operations: `6`

Eleven Labs is an advanced text-to-speech (TTS) platform that provides high-quality, natural Text To Speech services. It allows users to create custom voices, convert text into realistic speech, and supports multiple languages and sound styles.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.eleven_labs.edit_voice_settings` | `write` | `L1_generic_rest` | `rest` |
| `api.eleven_labs.get_voice_settings` | `read` | `L1_generic_rest` | `rest` |
| `api.eleven_labs.list_voices` | `read` | `L1_generic_rest` | `rest` |
| `api.eleven_labs.speech_to_speech_convert` | `write` | `L1_generic_rest` | `rest` |
| `api.eleven_labs.stream_text_to_speech` | `write` | `L1_generic_rest` | `rest` |
| `repo.eleven_labs.create_speech` | `write` | `L0_catalog_imported` | `connector` |
