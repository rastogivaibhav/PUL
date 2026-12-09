package sqlstore

import "testing"

func TestEmbeddedMigrationsPresent(t *testing.T) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil { t.Fatal(err) }
	if len(entries) == 0 { t.Fatal("expected embedded SQL migrations") }
}
