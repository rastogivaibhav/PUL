# Stripe PUL integration pack

Provider: `stripe`  
Maturity: `L1_generic_rest`  
Operations: `26`

Stripe is a comprehensive payment processing platform that enables businesses to accept online payments, manage subscriptions, handle refunds, and access detailed financial reporting. It provides secure payment infrastructure for e-commerce, SaaS, marketplaces, and mobile applications.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.stripe.attach_payment_method` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.cancel_subscription` | `destructive` | `L1_generic_rest` | `rest` |
| `api.stripe.create_coupon` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.create_invoice` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.create_invoice_item` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.create_payment_link` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.create_payment_method` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.create_price` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.create_refund` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.create_subscription` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.finalize_invoice` | `external_write` | `L1_generic_rest` | `rest` |
| `api.stripe.get_account_info` | `read` | `L1_generic_rest` | `rest` |
| `api.stripe.list_coupons` | `read` | `L1_generic_rest` | `rest` |
| `api.stripe.list_disputes` | `read` | `L1_generic_rest` | `rest` |
| `api.stripe.list_invoices` | `read` | `L1_generic_rest` | `rest` |
| `api.stripe.list_payment_intents` | `read` | `L1_generic_rest` | `rest` |
| `api.stripe.list_prices` | `read` | `L1_generic_rest` | `rest` |
| `api.stripe.list_products` | `read` | `L1_generic_rest` | `rest` |
| `api.stripe.list_subscriptions` | `read` | `L1_generic_rest` | `rest` |
| `api.stripe.retrieve_balance` | `read` | `L1_generic_rest` | `rest` |
| `api.stripe.update_customer_default_payment_method` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.update_dispute` | `write` | `L1_generic_rest` | `rest` |
| `api.stripe.update_subscription` | `write` | `L1_generic_rest` | `rest` |
| `email.stripe.create_customer` | `write` | `L1_generic_rest` | `rest` |
| `email.stripe.list_customers` | `read` | `L1_generic_rest` | `rest` |
| `repo.stripe.create_product` | `write` | `L1_generic_rest` | `rest` |
