# Cloudflare PUL integration pack

Provider: `cloudflare`  
Maturity: `L1_generic_rest`  
Operations: `7`

The Cloudflare API allows programmatic control over your Cloudflare account, including DNS, DDoS protection, and more.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.cloudflare.create_zone_dns_record` | `write` | `L1_generic_rest` | `rest` |
| `api.cloudflare.delete_zone_dns_record` | `destructive` | `L1_generic_rest` | `rest` |
| `api.cloudflare.get_zone_details` | `read` | `L1_generic_rest` | `rest` |
| `api.cloudflare.get_zone_dns_record_details` | `read` | `L1_generic_rest` | `rest` |
| `api.cloudflare.list_zone_dns_records` | `read` | `L1_generic_rest` | `rest` |
| `api.cloudflare.list_zones` | `read` | `L1_generic_rest` | `rest` |
| `api.cloudflare.update_zone_dns_record` | `write` | `L1_generic_rest` | `rest` |
