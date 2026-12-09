# SendGrid PUL integration pack

Provider: `sendgrid`  
Maturity: `L1_generic_rest`  
Operations: `65`

SendGrid is a cloud-based email service that delivers transactional and marketing emails. It provides a robust API for sending emails, managing email templates, and tracking email delivery status.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.sendgrid.create_domain_authentication` | `write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.create_verified_sender` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.delete_branded_link` | `destructive` | `L1_generic_rest` | `rest` |
| `api.sendgrid.delete_domain_authentication` | `destructive` | `L1_generic_rest` | `rest` |
| `api.sendgrid.delete_parse_webhook` | `destructive` | `L1_generic_rest` | `rest` |
| `api.sendgrid.delete_verified_sender` | `destructive` | `L1_generic_rest` | `rest` |
| `api.sendgrid.edit_verified_sender` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_all_verified_senders` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_branded_link` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_click_tracking_settings` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_completed_steps` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_default_branded_link` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_default_domain_authentication` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_domain_authentication_by_id` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_domain_warn_list` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_google_analytics_settings` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_open_tracking_settings` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_parse_webhook` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_parse_webhook_settings` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_parse_webhook_stats` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_subscription_tracking_settings` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.get_tracking_settings` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.list_authenticated_domains` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.list_branded_links` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.list_parse_webhooks` | `read` | `L1_generic_rest` | `rest` |
| `api.sendgrid.update_branded_link` | `write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.update_click_tracking_settings` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.update_domain_authentication` | `write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.update_google_analytics_settings` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.update_open_tracking_settings` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.update_parse_webhook` | `write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.update_subscription_tracking_settings` | `external_write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.validate_branded_link` | `write` | `L1_generic_rest` | `rest` |
| `api.sendgrid.validate_domain_authentication` | `write` | `L1_generic_rest` | `rest` |
| `calendar.sendgrid.create_event_webhook` | `external_write` | `L1_generic_rest` | `rest` |
| `calendar.sendgrid.delete_event_webhook` | `destructive` | `L1_generic_rest` | `rest` |
| `calendar.sendgrid.get_all_event_webhooks` | `read` | `L1_generic_rest` | `rest` |
| `calendar.sendgrid.get_event_webhook_settings` | `read` | `L1_generic_rest` | `rest` |
| `calendar.sendgrid.get_signed_webhook_public_key` | `read` | `L1_generic_rest` | `rest` |
| `calendar.sendgrid.test_event_webhook` | `external_write` | `L1_generic_rest` | `rest` |
| `calendar.sendgrid.toggle_signature_verification` | `write` | `L1_generic_rest` | `rest` |
| `calendar.sendgrid.update_event_webhook_settings` | `write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.associate_domain_with_subuser` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.create_branded_link` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.create_design` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.create_parse_webhook` | `write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.delete_design` | `destructive` | `L1_generic_rest` | `rest` |
| `email.sendgrid.duplicate_design` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.duplicate_prebuilt_design` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.email_dns_records` | `write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_browser_stats` | `read` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_client_type_stats` | `read` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_clients_stats` | `read` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_design` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_devices_stats` | `read` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_engagement_quality_scores` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_geo_stats` | `read` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_global_stats` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_mailbox_providers_stats` | `read` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_prebuilt_design` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.get_subusers_engagement_quality_scores` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.list_designs` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.list_prebuilt_designs` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.send_email` | `external_write` | `L1_generic_rest` | `rest` |
| `email.sendgrid.update_design` | `external_write` | `L1_generic_rest` | `rest` |
