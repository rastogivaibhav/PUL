# CoinMarketCap PUL integration pack

Provider: `coinmarketcap`  
Maturity: `L1_generic_rest`  
Operations: `44`

CoinMarketCap API provides cryptocurrency market data including listings, quotes, mapping and global metrics. API accessible is subject to the pricing tier of the user.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.coinmarketcap.blockchain_statistics_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cmc100_index_historical` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cmc100_index_latest` | `write` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cmc_crypto_fear_greed_historical` | `write` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cmc_crypto_fear_greed_latest` | `write` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_airdrop` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_airdrops` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_categories` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_category` | `write` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_id_map` | `write` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_listings_historical` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_listings_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_listings_new` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_market_pairs_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_ohlcv_historical_v2` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_ohlcv_latest_v2` | `write` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_price_performance_stats_latest_v2` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_quotes_historical_v2` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_quotes_historical_v3` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_quotes_latest_v2` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_trending_gainers_losers` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.cryptocurrency_trending_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.dex_listings_quotes` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.dex_networks_list` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.dex_pairs_ohlcv_historical` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.dex_pairs_ohlcv_latest` | `write` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.dex_pairs_quotes_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.dex_pairs_trade_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.dex_spot_pairs_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.exchange_assets` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.exchange_listings_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.exchange_map` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.exchange_market_pairs_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.exchange_quotes_historical` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.exchange_quotes_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.fiat_map` | `write` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.global_metrics_quotes_historical` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.global_metrics_quotes_latest` | `read` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.key_info` | `write` | `L1_generic_rest` | `rest` |
| `api.coinmarketcap.price_conversion_v2` | `read` | `L1_generic_rest` | `rest` |
| `doc.coinmarketcap.cryptocurrency_metadata_v2` | `write` | `L1_generic_rest` | `rest` |
| `doc.coinmarketcap.cryptocurrency_trending_most_visited` | `read` | `L1_generic_rest` | `rest` |
| `doc.coinmarketcap.dex_metadata` | `read` | `L1_generic_rest` | `rest` |
| `doc.coinmarketcap.exchange_info` | `read` | `L1_generic_rest` | `rest` |
