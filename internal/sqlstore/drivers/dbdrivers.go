//go:build dbdrivers

// Package drivers wires production database/sql drivers into PUL release builds.
//
// Build with:
//   go build -tags dbdrivers ./cmd/pul
//
// Required modules for release builds:
//   modernc.org/sqlite
//   github.com/jackc/pgx/v5/stdlib
//
// They are intentionally behind a build tag so the offline/core build remains
// dependency-light while the distribution profile can lock and vendor DB drivers.
package drivers

import (
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)
