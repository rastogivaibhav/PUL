# Resend PUL integration pack

Provider: `resend`  
Maturity: `L1_generic_rest`  
Operations: `28`

Resend is the email API for developers. It provides a modern API for sending transactional emails, managing email templates, and tracking email delivery status with comprehensive analytics.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.resend.create_api_key` | `external_write` | `L1_generic_rest` | `rest` |
| `api.resend.create_audience` | `write` | `L1_generic_rest` | `rest` |
| `api.resend.create_broadcast` | `external_write` | `L1_generic_rest` | `rest` |
| `api.resend.create_contact` | `write` | `L1_generic_rest` | `rest` |
| `api.resend.create_domain` | `external_write` | `L1_generic_rest` | `rest` |
| `api.resend.delete_api_key` | `destructive` | `L1_generic_rest` | `rest` |
| `api.resend.delete_audience` | `destructive` | `L1_generic_rest` | `rest` |
| `api.resend.delete_broadcast` | `destructive` | `L1_generic_rest` | `rest` |
| `api.resend.delete_contact` | `destructive` | `L1_generic_rest` | `rest` |
| `api.resend.delete_domain` | `destructive` | `L1_generic_rest` | `rest` |
| `api.resend.list_api_keys` | `read` | `L1_generic_rest` | `rest` |
| `api.resend.list_audiences` | `read` | `L1_generic_rest` | `rest` |
| `api.resend.list_broadcasts` | `read` | `L1_generic_rest` | `rest` |
| `api.resend.list_contacts` | `read` | `L1_generic_rest` | `rest` |
| `api.resend.list_domains` | `read` | `L1_generic_rest` | `rest` |
| `api.resend.retrieve_audience` | `read` | `L1_generic_rest` | `rest` |
| `api.resend.retrieve_broadcast` | `read` | `L1_generic_rest` | `rest` |
| `api.resend.retrieve_contact` | `read` | `L1_generic_rest` | `rest` |
| `api.resend.retrieve_domain` | `read` | `L1_generic_rest` | `rest` |
| `api.resend.send_broadcast` | `external_write` | `L1_generic_rest` | `rest` |
| `api.resend.update_contact` | `write` | `L1_generic_rest` | `rest` |
| `api.resend.update_domain` | `write` | `L1_generic_rest` | `rest` |
| `api.resend.verify_domain` | `write` | `L1_generic_rest` | `rest` |
| `email.resend.cancel_email` | `write` | `L1_generic_rest` | `rest` |
| `email.resend.retrive_email` | `read` | `L1_generic_rest` | `rest` |
| `email.resend.send_batch_emails` | `external_write` | `L1_generic_rest` | `rest` |
| `email.resend.send_email` | `external_write` | `L1_generic_rest` | `rest` |
| `email.resend.update_email` | `write` | `L1_generic_rest` | `rest` |
