# Firecrawl PUL integration pack

Provider: `firecrawl`  
Maturity: `L1_generic_rest`  
Operations: `13`

Firecrawl API provides web scraping, crawling, mapping, extraction, and search capabilities. Extract content from any webpage, crawl entire websites, get complete URL lists, extract structured data, and search the web.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.firecrawl.cancel_crawl` | `destructive` | `L1_generic_rest` | `rest` |
| `api.firecrawl.crawl` | `write` | `L1_generic_rest` | `rest` |
| `api.firecrawl.get_batch_scrape_errors` | `read` | `L1_generic_rest` | `rest` |
| `api.firecrawl.get_batch_scrape_status` | `read` | `L1_generic_rest` | `rest` |
| `api.firecrawl.get_crawl_errors` | `read` | `L1_generic_rest` | `rest` |
| `api.firecrawl.get_crawl_status` | `read` | `L1_generic_rest` | `rest` |
| `api.firecrawl.get_credit_usage` | `read` | `L1_generic_rest` | `rest` |
| `api.firecrawl.get_extract_status` | `read` | `L1_generic_rest` | `rest` |
| `api.firecrawl.map` | `write` | `L1_generic_rest` | `rest` |
| `doc.firecrawl.batch_scrape` | `write` | `L1_generic_rest` | `rest` |
| `doc.firecrawl.extract` | `write` | `L1_generic_rest` | `rest` |
| `doc.firecrawl.scrape` | `write` | `L1_generic_rest` | `rest` |
| `doc.firecrawl.search` | `read` | `L1_generic_rest` | `rest` |
