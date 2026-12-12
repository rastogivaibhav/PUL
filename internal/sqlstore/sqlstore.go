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
	if driverName == "sqlite" {
		var err error
		dsn, err = sqliteDSN(dsn)
		if err != nil { return nil, err }
	}
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, err
	}
	if driverName == "sqlite" { db.SetMaxOpenConns(1) }
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.Migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if driverName == "sqlite" {
		if err := s.checkSQLite(ctx); err != nil { db.Close(); return nil, err }
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }
func (s *Store) Migrate(ctx context.Context) error {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil { return err }
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil { return err }
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS pul_schema_migrations(version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)"); err != nil { return err }
	known := make(map[string]bool)
	for _, e := range entries { if !e.IsDir() { known[e.Name()] = true } }
	rows, err := tx.QueryContext(ctx, "SELECT version FROM pul_schema_migrations")
	if err != nil { return err }
	applied := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil { rows.Close(); return err }
		if !known[name] { rows.Close(); return fmt.Errorf("unsupported schema version %s", name) }
		applied[name] = true
	}
	if err := rows.Err(); err != nil { rows.Close(); return err }
	rows.Close()
	missing := false
	for _, e := range entries {
		if e.IsDir() { continue }
		name := e.Name()
		if applied[name] {
			if missing { return fmt.Errorf("noncontiguous schema history") }
			continue
		}
		missing = true
		b, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil { return err }
		if _, err := tx.ExecContext(ctx, string(b)); err != nil { return fmt.Errorf("migration %s: %w", name, err) }
		if _, err := tx.ExecContext(ctx, "INSERT INTO pul_schema_migrations(version, applied_at) VALUES(?,?)", name, time.Now().UTC().Format(time.RFC3339Nano)); err != nil { return err }
	}
	return tx.Commit()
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
	if err:=checkReceiptCapacity(tx,r.ID);err!=nil{tx.Rollback();return err}
 if _, err = tx.Exec(`INSERT INTO receipts(id,json,ts,idempotency_key) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET json=excluded.json,ts=excluded.ts,idempotency_key=excluded.idempotency_key`, r.ID, encode(r), r.Timestamp.Format(time.RFC3339Nano), r.IdempotencyKey); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := bindReceipt(tx, r); err != nil { tx.Rollback(); return err }
	if err := appendStorageEvent(tx, "receipt", r.ID, string(r.ExecutionStatus)); err != nil { tx.Rollback(); return err }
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

	if err:=checkReceiptCapacity(tx,receiptID);err!=nil{return model.Receipt{},false,err}
 placeholder := model.Receipt{
		ID: receiptID, Timestamp: time.Now().UTC(), App: appID, Operation: operation,
		ExecutionStatus: model.ExecInProgress, IdempotencyKey: key, InputHash: inputHash,
	}
	if _, err := tx.Exec(`INSERT INTO receipts(id,json,ts,idempotency_key) VALUES(?,?,?,?)`, receiptID, encode(placeholder), placeholder.Timestamp.Format(time.RFC3339Nano), key); err != nil {
		return model.Receipt{}, false, err
	}
	if err := appendStorageEvent(tx, "receipt", receiptID, string(model.ExecInProgress)); err != nil { return model.Receipt{}, false, err }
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
	tx, err := s.db.Begin()
	if err != nil { return err }
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO approvals(id,json,created_at,status) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET json=excluded.json,status=excluded.status`, a.ID, encode(a), a.CreatedAt.Format(time.RFC3339Nano), a.Status); err != nil { return err }
	if err := appendStorageEvent(tx, "approval", a.ID, a.Status); err != nil { return err }
	return tx.Commit()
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
	if err:=checkReceiptCapacity(tx,r.ID);err!=nil{tx.Rollback();return err}
 if _, err = tx.Exec(`INSERT INTO receipts(id,json,ts,idempotency_key) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET json=excluded.json,ts=excluded.ts,idempotency_key=excluded.idempotency_key`, r.ID, encode(r), r.Timestamp.Format(time.RFC3339Nano), r.IdempotencyKey); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := bindReceipt(tx, r); err != nil { tx.Rollback(); return err }
	if err := appendStorageEvent(tx, "receipt", r.ID, string(r.ExecutionStatus)); err != nil { tx.Rollback(); return err }
	if err := appendStorageEvent(tx, "approval", a.ID, a.Status); err != nil { tx.Rollback(); return err }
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
func (s *Store) DecideApproval(id,status,by string)(model.ApprovalRequest,error){
 tx,err:=s.db.Begin();if err!=nil{return model.ApprovalRequest{},err};defer tx.Rollback()
 var raw string
 if err:=tx.QueryRow("SELECT json FROM approvals WHERE id=? AND status='pending'",id).Scan(&raw);err!=nil{return model.ApprovalRequest{},err}
 var a model.ApprovalRequest
 if err:=decode(raw,&a);err!=nil{return a,err}
 now:=time.Now().UTC();a.Status=status;a.DecidedAt=&now;a.DecisionBy=by
 res,err:=tx.Exec("UPDATE approvals SET json=?,status=? WHERE id=? AND status='pending'",encode(a),status,id);if err!=nil{return a,err}
 n,err:=res.RowsAffected();if err!=nil||n!=1{return a,fmt.Errorf("approval already decided")}
 if err:=appendStorageEvent(tx,"approval",id,status);err!=nil{return a,err}
 return a,tx.Commit()
}

// Run only during runtime startup, before accepting requests. Interrupted
// reservations remain bound even when the external result cannot be known.
func(s *Store) RecoverInterrupted(ctx context.Context)error{
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 rows,err:=tx.QueryContext(ctx,"SELECT json FROM receipts");if err!=nil{return err}
 var pending []model.Receipt
 for rows.Next(){var raw string;if err:=rows.Scan(&raw);err!=nil{rows.Close();return err};var rec model.Receipt;if err:=decode(raw,&rec);err!=nil{rows.Close();return err};if rec.ExecutionStatus==model.ExecInProgress{pending=append(pending,rec)}}
 err=rows.Err();rows.Close();if err!=nil{return err}
 for _,rec:=range pending{rec.ExecutionStatus=model.ExecUncertain;rec.ProviderEffect="attempted_unknown";rec.Error="interrupted execution; reconcile before retrying";if _,err:=tx.ExecContext(ctx,"UPDATE receipts SET json=? WHERE id=?",encode(rec),rec.ID);err!=nil{return err};if err:=appendStorageEvent(tx,"receipt",rec.ID,string(rec.ExecutionStatus));err!=nil{return err}}
 return tx.Commit()
}

func(s *Store) ClaimApproval(expected,next model.ApprovalRequest,r model.Receipt)error{
 tx,err:=s.db.Begin();if err!=nil{return err};defer tx.Rollback()
 var raw string
 if err:=tx.QueryRow("SELECT json FROM approvals WHERE id=? AND status='pending'",expected.ID).Scan(&raw);err!=nil{return err}
 var current model.ApprovalRequest;if err:=decode(raw,&current);err!=nil{return err}
 if !model.ValidApprovalClaim(current,expected,next,r,time.Now().UTC()){return fmt.Errorf("approval claim rejected")}
 if err:=tx.QueryRow("SELECT json FROM receipts WHERE id=?",r.ID).Scan(&raw);err!=nil{return err}
 var old model.Receipt;if err:=decode(raw,&old);err!=nil{return err}
 if old.ApprovalID!=expected.ID||old.ExecutionStatus!=model.ExecApprovalRequired{return fmt.Errorf("approval receipt unavailable")}
 if next.Status=="approved"&&(old.InputHash!=r.InputHash||old.PolicyVersion!=r.PolicyVersion||old.Connection!=r.Connection||old.IdempotencyKey!=r.IdempotencyKey){return fmt.Errorf("approval receipt binding mismatch")}
 result,err:=tx.Exec("UPDATE approvals SET json=?,status=? WHERE id=? AND status='pending'",encode(next),next.Status,next.ID);if err!=nil{return err}
 n,err:=result.RowsAffected();if err!=nil||n!=1{return fmt.Errorf("approval already consumed")}
 if _,err:=tx.Exec("UPDATE receipts SET json=?,ts=? WHERE id=?",encode(r),r.Timestamp.Format(time.RFC3339Nano),r.ID);err!=nil{return err}
 if err:=bindReceipt(tx,r);err!=nil{return err}
 if err:=appendStorageEvent(tx,"receipt",r.ID,string(r.ExecutionStatus));err!=nil{return err}
 if err:=appendStorageEvent(tx,"approval",next.ID,next.Status);err!=nil{return err}
 return tx.Commit()
}

func checkReceiptCapacity(tx *sql.Tx,id string)error{
 var existing int
 if err:=tx.QueryRow("SELECT COUNT(*) FROM receipts WHERE id=?",id).Scan(&existing);err!=nil{return err}
 if existing>0{return nil}
 var n int
 if err:=tx.QueryRow("SELECT COUNT(*) FROM receipts").Scan(&n);err!=nil{return err}
 if n>=model.EvidenceLimit(){return model.ErrEvidenceQuota}
 return nil
}
func(s *Store) ReceiptEvents(id string)([]model.ReceiptEvent,error){
 rows,err:=s.db.Query("SELECT status,created_at FROM storage_events WHERE entity_id=? AND kind IN ('receipt','receipt_imported') ORDER BY id",id);if err!=nil{return nil,err};defer rows.Close()
 out:=[]model.ReceiptEvent{}
 for rows.Next(){var e model.ReceiptEvent;var raw string;e.ReceiptID=id;if err:=rows.Scan(&e.Status,&raw);err!=nil{return nil,err};e.Timestamp,err=time.Parse(time.RFC3339Nano,raw);if err!=nil{return nil,err};out=append(out,e)}
 return out,rows.Err()
}
func(s *Store) PruneReceipts(before time.Time)(int,error){
 tx,err:=s.db.Begin();if err!=nil{return 0,err};defer tx.Rollback()
 protected:=map[string]bool{}
 rows,err:=tx.Query("SELECT json FROM approvals");if err!=nil{return 0,err}
 for rows.Next(){var raw string;var a model.ApprovalRequest;if err:=rows.Scan(&raw);err!=nil{rows.Close();return 0,err};if err:=decode(raw,&a);err!=nil{rows.Close();return 0,err};protected[a.ReceiptID]=true}
 if err:=rows.Err();err!=nil{rows.Close();return 0,err};rows.Close()
 rows,err=tx.Query("SELECT json FROM receipts");if err!=nil{return 0,err}
 ids:=[]string{}
 for rows.Next(){var raw string;var r model.Receipt;if err:=rows.Scan(&raw);err!=nil{rows.Close();return 0,err};if err:=decode(raw,&r);err!=nil{rows.Close();return 0,err};if !protected[r.ID]&&!model.RetainReceipt(r,before){ids=append(ids,r.ID)}}
 if err:=rows.Err();err!=nil{rows.Close();return 0,err};rows.Close()
 for _,id:=range ids{if _,err:=tx.Exec("DELETE FROM storage_events WHERE entity_id=? AND kind IN ('receipt','receipt_imported')",id);err!=nil{return 0,err};if _,err:=tx.Exec("DELETE FROM receipts WHERE id=?",id);err!=nil{return 0,err}}
 if err:=tx.Commit();err!=nil{return 0,err};return len(ids),nil
}

func(s *Store) Readiness(ctx context.Context)error{
 if err:=s.db.PingContext(ctx);err!=nil{return err}
 return s.checkSQLite(ctx)
}

func(s *Store) ApplyConfig(change model.ConfigChange)(model.App,error){
 tx,err:=s.db.Begin();if err!=nil{return model.App{},err};defer tx.Rollback()
 var raw string;var old model.App
 if err=tx.QueryRow("SELECT json FROM apps WHERE id=?",change.AppID).Scan(&raw);err!=nil{if err==sql.ErrNoRows{return model.App{},model.ErrStaleConfig};return model.App{},err}
 if err=decode(raw,&old);err!=nil{return model.App{},err}
 next,event,err:=model.ConfigTransition(old,change);if err!=nil{return model.App{},err}
 res,err:=tx.Exec("UPDATE apps SET json=? WHERE id=? AND json=?",encode(next),change.AppID,raw);if err!=nil{return model.App{},err};n,err:=res.RowsAffected();if err!=nil{return model.App{},err};if n!=1{return model.App{},model.ErrStaleConfig}
 if err=appendStorageEvent(tx,"config_applied",next.ID,encode(event));err!=nil{return model.App{},err}
 if err=tx.Commit();err!=nil{return model.App{},err};return next,nil
}
func(s *Store) ConfigHistory(app string)([]model.ConfigEvent,error){
 rows,err:=s.db.Query("SELECT status FROM storage_events WHERE kind='config_applied' AND entity_id=? ORDER BY id",app);if err!=nil{return nil,err};defer rows.Close()
 out:=[]model.ConfigEvent{};for rows.Next(){var raw string;var e model.ConfigEvent;if err:=rows.Scan(&raw);err!=nil{return nil,err};if err:=decode(raw,&e);err!=nil{return nil,err};out=append(out,e)};return out,rows.Err()
}
