# CoinGecko PUL integration pack

Provider: `coingecko`  
Maturity: `L1_generic_rest`  
Operations: `5`

CoinGecko provides a comprehensive cryptocurrency API that allows users to track price, volume, market cap, and other market data for thousands of cryptocurrencies. It offers real-time market data, historical price information, and various market metrics for digital assets.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.coingecko.get_coin_market_chart` | `read` | `L1_generic_rest` | `rest` |
| `api.coingecko.get_coin_ohlc` | `read` | `L1_generic_rest` | `rest` |
| `api.coingecko.get_coins_list` | `read` | `L1_generic_rest` | `rest` |
| `api.coingecko.get_simple_price` | `write` | `L1_generic_rest` | `rest` |
| `api.coingecko.search` | `read` | `L1_generic_rest` | `rest` |
