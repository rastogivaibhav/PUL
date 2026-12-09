# arXiv PUL integration pack

Provider: `arxiv`  
Maturity: `L1_generic_rest`  
Operations: `5`

arXiv is an open-access repository of electronic preprints and postprints approved for posting after moderation, but not peer review. It consists of scientific papers in the fields of mathematics, physics, astronomy, electrical engineering, computer science, quantitative biology, statistics, mathematical finance and economics.

| Operation | Risk | Maturity | Protocol |
|---|---|---|---|
| `api.arxiv.download_paper` | `read` | `L1_generic_rest` | `rest` |
| `api.arxiv.get_categories` | `read` | `L1_generic_rest` | `rest` |
| `api.arxiv.get_daily_updates` | `write` | `L1_generic_rest` | `rest` |
| `api.arxiv.get_paper_metadata` | `read` | `L1_generic_rest` | `rest` |
| `api.arxiv.search_papers` | `read` | `L1_generic_rest` | `rest` |
