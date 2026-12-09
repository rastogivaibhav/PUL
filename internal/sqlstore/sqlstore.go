package sqlstore

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/vaibhav/pul/internal/model"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type Store struct{ db *sql.DB }

func Open(ctx context.Context, driverName, dsn string) (*Store, error) {
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.Migrate(ctx); err != nil {
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }
func (s *Store) Migrate(ctx context.Context) error {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS pul_schema_migrations(version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		var exists int
		_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM pul_schema_migrations WHERE version = ?`, name).Scan(&exists)
		if exists > 0 {
			continue
		}
		b, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(b)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO pul_schema_migrations(version, applied_at) VALUES(?, ?)`, name, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func encode(v any) string                    { b, _ := json.Marshal(v); return string(b) }
func decode[T any](raw string, out *T) error { return json.Unmarshal([]byte(raw), out) }
func idempotencyIndexKey(appID, key string) string {
	b, _ := json.Marshal([2]string{appID, key})
	return string(b)
}

func (s *Store) CreateApp(a model.App) (bool, error) {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	result, err := s.db.Exec(`INSERT INTO apps(id,json,created_at) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING`, a.ID, encode(a), a.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return false, err
	}
	created, err := result.RowsAffected()
	return created == 1, err
}

func (s *Store) UpsertApp(a model.App) error {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.Exec(`INSERT INTO apps(id,json,created_at) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET json=excluded.json`, a.ID, encode(a), a.CreatedAt.Format(time.RFC3339Nano))
	return err
}
func (s *Store) GetApp(id string) (model.App, bool) {
	var raw string
	if err := s.db.QueryRow(`SELECT json FROM apps WHERE id=?`, id).Scan(&raw); err != nil {
		return model.App{}, false
	}
	var a model.App
	return a, decode(raw, &a) == nil
}
func (s *Store) ListApps() []model.App {
	rows, err := s.db.Query(`SELECT json FROM apps ORDER BY id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []model.App{}
	for rows.Next() {
		var raw string
		_ = rows.Scan(&raw)
		var a model.App
		if decode(raw, &a) == nil {
			out = append(out, a)
		}
	}
	return out
}
func (s *Store) SaveReceipt(r model.Receipt) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO receipts(id,json,ts,idempotency_key) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET json=excluded.json,ts=excluded.ts,idempotency_key=excluded.idempotency_key`, r.ID, encode(r), r.Timestamp.Format(time.RFC3339Nano), r.IdempotencyKey); err != nil {
		_ = tx.Rollback()
		return err
	}
	if r.IdempotencyKey != "" {
		if _, err = tx.Exec(`INSERT INTO idempotency(key,receipt_id) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET receipt_id=excluded.receipt_id`, idempotencyIndexKey(r.App, r.IdempotencyKey), r.ID); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) GetReceipt(id string) (model.Receipt, bool) {
	var raw string
	if err := s.db.QueryRow(`SELECT json FROM receipts WHERE id=?`, id).Scan(&raw); err != nil {
		return model.Receipt{}, false
	}
	var r model.Receipt
	return r, decode(raw, &r) == nil
}
func (s *Store) ReserveIdempotency(appID, key, receiptID, operation, inputHash string) (model.Receipt, bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.Receipt{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	scoped := idempotencyIndexKey(appID, key)
	result, err := tx.Exec(`INSERT INTO idempotency(key,receipt_id) VALUES(?,?) ON CONFLICT(key) DO NOTHING`, scoped, receiptID)
	if err != nil {
		return model.Receipt{}, false, err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return model.Receipt{}, false, err
	}
	if inserted == 0 {
		var existingID string
		if err := tx.QueryRow(`SELECT receipt_id FROM idempotency WHERE key=?`, scoped).Scan(&existingID); err != nil {
			return model.Receipt{}, false, err
		}
		var raw string
		if err := tx.QueryRow(`SELECT json FROM receipts WHERE id=?`, existingID).Scan(&raw); err == nil {
			var receipt model.Receipt
			if err := decode(raw, &receipt); err != nil {
				return model.Receipt{}, false, err
			}
			if err := tx.Commit(); err != nil {
				return model.Receipt{}, false, err
			}
			return receipt, true, nil
		} else if err != sql.ErrNoRows {
			return model.Receipt{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return model.Receipt{}, false, err
		}
		return model.Receipt{ID: existingID, App: appID, Operation: operation, IdempotencyKey: key, InputHash: inputHash, ExecutionStatus: model.ExecInProgress}, true, nil
	}

	placeholder := model.Receipt{
		ID: receiptID, Timestamp: time.Now().UTC(), App: appID, Operation: operation,
		ExecutionStatus: model.ExecInProgress, IdempotencyKey: key, InputHash: inputHash,
	}
	if _, err := tx.Exec(`INSERT INTO receipts(id,json,ts,idempotency_key) VALUES(?,?,?,?)`, receiptID, encode(placeholder), placeholder.Timestamp.Format(time.RFC3339Nano), key); err != nil {
		return model.Receipt{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return model.Receipt{}, false, err
	}
	return model.Receipt{}, false, nil
}

func (s *Store) ReceiptForIdempotency(appID, key string) (model.Receipt, bool) {
	var id string
	if err := s.db.QueryRow(`SELECT receipt_id FROM idempotency WHERE key=?`, idempotencyIndexKey(appID, key)).Scan(&id); err != nil {
		return model.Receipt{}, false
	}
	return s.GetReceipt(id)
}
func (s *Store) ListReceipts() []model.Receipt {
	rows, err := s.db.Query(`SELECT json FROM receipts ORDER BY ts DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []model.Receipt{}
	for rows.Next() {
		var raw string
		_ = rows.Scan(&raw)
		var r model.Receipt
		if decode(raw, &r) == nil {
			out = append(out, r)
		}
	}
	return out
}
func (s *Store) SaveApproval(a model.ApprovalRequest) error {
	_, err := s.db.Exec(`INSERT INTO approvals(id,json,created_at,status) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET json=excluded.json,status=excluded.status`, a.ID, encode(a), a.CreatedAt.Format(time.RFC3339Nano), a.Status)
	return err
}
func (s *Store) SaveApprovalAndReceipt(a model.ApprovalRequest, r model.Receipt) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO approvals(id,json,created_at,status) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET json=excluded.json,status=excluded.status`, a.ID, encode(a), a.CreatedAt.Format(time.RFC3339Nano), a.Status); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err = tx.Exec(`INSERT INTO receipts(id,json,ts,idempotency_key) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET json=excluded.json,ts=excluded.ts,idempotency_key=excluded.idempotency_key`, r.ID, encode(r), r.Timestamp.Format(time.RFC3339Nano), r.IdempotencyKey); err != nil {
		_ = tx.Rollback()
		return err
	}
	if r.IdempotencyKey != "" {
		if _, err = tx.Exec(`INSERT INTO idempotency(key,receipt_id) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET receipt_id=excluded.receipt_id`, idempotencyIndexKey(r.App, r.IdempotencyKey), r.ID); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) UpdateApprovalAndReceipt(a model.ApprovalRequest, r model.Receipt) error {
	return s.SaveApprovalAndReceipt(a, r)
}
func (s *Store) GetApproval(id string) (model.ApprovalRequest, bool) {
	var raw string
	if err := s.db.QueryRow(`SELECT json FROM approvals WHERE id=?`, id).Scan(&raw); err != nil {
		return model.ApprovalRequest{}, false
	}
	var a model.ApprovalRequest
	return a, decode(raw, &a) == nil
}
func (s *Store) ListApprovals() []model.ApprovalRequest {
	rows, err := s.db.Query(`SELECT json FROM approvals ORDER BY created_at DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []model.ApprovalRequest{}
	for rows.Next() {
		var raw string
		_ = rows.Scan(&raw)
		var a model.ApprovalRequest
		if decode(raw, &a) == nil {
			out = append(out, a)
		}
	}
	return out
}
func (s *Store) DecideApproval(id, status, by string) (model.ApprovalRequest, error) {
	a, ok := s.GetApproval(id)
	if !ok {
		return model.ApprovalRequest{}, fmt.Errorf("approval not found")
	}
	if a.Status != "pending" {
		return a, fmt.Errorf("approval already decided")
	}
	now := time.Now().UTC()
	a.Status = status
	a.DecidedAt = &now
	a.DecisionBy = by
	return a, s.SaveApproval(a)
}
