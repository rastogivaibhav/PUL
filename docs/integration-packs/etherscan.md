# Etherscan PUL integration pack

Provider: `etherscan`  
Maturity: `L1_generic_rest`  
Operations: `5`

The Etherscan API provides access to Ethereum blockchain data, including account balances, transactions, smart contracts, and network statistics.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.etherscan.get_account_balance` | `read` | `L1_generic_rest` | `rest` |
| `api.etherscan.get_gas_price` | `read` | `L1_generic_rest` | `rest` |
| `api.etherscan.get_token_balance` | `read` | `L1_generic_rest` | `rest` |
| `api.etherscan.get_transactions` | `read` | `L1_generic_rest` | `rest` |
| `repo.etherscan.get_contract_source` | `read` | `L1_generic_rest` | `rest` |
