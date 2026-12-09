# DB driver distribution profile

PUL uses `database/sql` so the core repository does not depend on one cloud or one DB implementation.

For the final release binary, create one distribution profile that links drivers explicitly:

```go
package dbdrivers

import (
    _ "modernc.org/sqlite"
    _ "github.com/lib/pq"
)
```

This scaffold does not vendor external drivers because it is designed to compile in an offline build environment. The SQL repository and migration files are ready; the distribution step must add and lock the chosen drivers in `go.mod`.

Recommended final choices:

- SQLite local mode: `modernc.org/sqlite` for no CGO, or `github.com/mattn/go-sqlite3` if CGO is acceptable.
- Postgres server mode: `github.com/jackc/pgx/v5/stdlib` or `github.com/lib/pq`.
