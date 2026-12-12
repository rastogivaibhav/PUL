package sqlstore

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "time"

 "github.com/vaibhav/pul/internal/store"
)

const currentSchema = "0002_durable_local.sql"

func digest(b []byte)string{sum:=sha256.Sum256(b);return hex.EncodeToString(sum[:])}
func digestFile(path string)(string,error){
 f,err:=os.Open(path);if err!=nil{return "",err};defer f.Close()
 h:=sha256.New();if _,err=io.Copy(h,f);err!=nil{return "",err};return hex.EncodeToString(h.Sum(nil)),nil
}
func writeExclusive(path string,b []byte)error{
 f,err:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if err!=nil{return err}
 if _,err=f.Write(b);err==nil{err=f.Sync()}
 closeErr:=f.Close();if err==nil{err=closeErr};if err!=nil{os.Remove(path)};return err
}

// HasImported checks the original legacy file, never silently hides a modified legacy workspace.
func(s *Store) HasImported(ctx context.Context,path string)bool{
 d,err:=digestFile(path);if err!=nil{return false}
 var saved string
 return s.db.QueryRowContext(ctx,"SELECT value FROM store_metadata WHERE key='legacy_sha256'").Scan(&saved)==nil && saved==d
}

// ImportJSON is an explicit offline migration. The untouched source and exact-byte backup survive every error.
func(s *Store) ImportJSON(ctx context.Context,path string)error{
 info,err:=os.Stat(path);if err!=nil{return err}
 if !info.Mode().IsRegular()||info.Size()>64<<20{return fmt.Errorf("legacy source must be a regular JSON file <=64 MiB")}
 raw,err:=os.ReadFile(path);if err!=nil{return err}
 var old store.State
 if err=json.Unmarshal(raw,&old);err!=nil{return err}
 if old.Apps==nil||old.Receipts==nil||old.Approvals==nil||old.Idempotency==nil{return fmt.Errorf("legacy state missing required maps")}
 d:=digest(raw)
 backup:=path+".pul-f02.bak"
 if err=writeExclusive(backup,raw);err!=nil{
  if !os.IsExist(err){return err}
  info,statErr:=os.Lstat(backup);if statErr!=nil||!info.Mode().IsRegular(){return fmt.Errorf("invalid existing legacy backup")}
 }
 if saved,err:=digestFile(backup);err!=nil||saved!=d{return fmt.Errorf("legacy backup digest mismatch")}
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var prior string
 if tx.QueryRowContext(ctx,"SELECT value FROM store_metadata WHERE key='legacy_sha256'").Scan(&prior)==nil && prior==d{return nil}
 for _,table:=range []string{"apps","receipts","approvals","idempotency","storage_events","store_metadata"}{
  var n int;if err:=tx.QueryRowContext(ctx,"SELECT COUNT(*) FROM "+table).Scan(&n);err!=nil{return err};if n!=0{return fmt.Errorf("target is not empty: %s",table)}
 }
 for id,a:=range old.Apps {
  if id!=a.ID||id==""{return fmt.Errorf("invalid legacy app ID")}
  if _,err:=tx.ExecContext(ctx,"INSERT INTO apps(id,json,created_at) VALUES(?,?,?)",id,encode(a),a.CreatedAt.Format(time.RFC3339Nano));err!=nil{return err}
 }
 for id,r:=range old.Receipts {
  if id!=r.ID||id==""{return fmt.Errorf("invalid legacy receipt ID")}
  if _,err:=tx.ExecContext(ctx,"INSERT INTO receipts(id,json,ts,idempotency_key) VALUES(?,?,?,?)",id,encode(r),r.Timestamp.Format(time.RFC3339Nano),r.IdempotencyKey);err!=nil{return err}
  if err:=bindReceipt(tx,r);err!=nil{return err}
  if err:=appendStorageEvent(tx,"receipt_imported",id,string(r.ExecutionStatus));err!=nil{return err}
 }
 for key,id:=range old.Idempotency {
  r,ok:=old.Receipts[id];if !ok||r.IdempotencyKey==""||(key!=r.IdempotencyKey&&key!=idempotencyIndexKey(r.App,r.IdempotencyKey)){return fmt.Errorf("invalid legacy idempotency mapping")}
 }
 for id,a:=range old.Approvals{
  if id!=a.ID||id==""{return fmt.Errorf("invalid legacy approval ID")}
  if _,ok:=old.Receipts[a.ReceiptID];!ok{return fmt.Errorf("orphan legacy approval")}
  if _,err:=tx.ExecContext(ctx,"INSERT INTO approvals(id,json,created_at,status) VALUES(?,?,?,?)",id,encode(a),a.CreatedAt.Format(time.RFC3339Nano),a.Status);err!=nil{return err}
  if err:=appendStorageEvent(tx,"approval_imported",id,a.Status);err!=nil{return err}
 }
 // Check exact serialized content and counts before committing, not just successful SQL inserts.
 for _,table:=range []string{"apps","receipts","approvals"}{
  expected:=map[string]string{}
  switch table{case "apps":for id,v:=range old.Apps{expected[id]=encode(v)}
  case "receipts":for id,v:=range old.Receipts{expected[id]=encode(v)}
  case "approvals":for id,v:=range old.Approvals{expected[id]=encode(v)}}
  rows,err:=tx.QueryContext(ctx,"SELECT id,json FROM "+table);if err!=nil{return err}
  n:=0
  for rows.Next(){var id,body string;if err:=rows.Scan(&id,&body);err!=nil{rows.Close();return err};if expected[id]!=body{rows.Close();return fmt.Errorf("import content mismatch")};n++}
  err=rows.Err();rows.Close();if err!=nil{return err};if n!=len(expected){return fmt.Errorf("import count mismatch")}
 }
 if _,err=tx.ExecContext(ctx,"INSERT INTO store_metadata(key,value) VALUES('legacy_sha256',?)",d);err!=nil{return err}
 // The original may not be concurrently edited during this offline operation.
 if actual,err:=digestFile(path);err!=nil||actual!=d{return fmt.Errorf("legacy source changed during import")}
 return tx.Commit()
}

type backupManifest struct{Schema string `json:"schema"`; SHA256 string `json:"sha256"`}

// VACUUM INTO takes a consistent SQLite snapshot, even with an open database.
func(s *Store) Backup(ctx context.Context,path string)error{
 abs,err:=filepath.Abs(path);if err!=nil{return err}
 f,err:=os.OpenFile(abs,os.O_CREATE|os.O_EXCL|os.O_RDWR,0600);if err!=nil{return err};if err=f.Close();err!=nil{return err}
 success:=false;defer func(){if !success{os.Remove(abs)}}()
 if _,err=s.db.ExecContext(ctx,"VACUUM INTO ?",abs);err!=nil{return err}
 d,err:=digestFile(abs);if err!=nil{return err}
 b,err:=json.MarshalIndent(backupManifest{currentSchema,d},"","  ");if err!=nil{return err}
 if err=writeExclusive(abs+".manifest.json",b);err!=nil{return err}
 success=true;return nil
}

// Restore only creates a new database. Never overwrite an existing workspace.
func Restore(ctx context.Context,backup,target string)error{
 raw,err:=os.ReadFile(backup+".manifest.json");if err!=nil{return err}
 var manifest backupManifest;if err=json.Unmarshal(raw,&manifest);err!=nil{return err}
 if manifest.Schema!=currentSchema{return fmt.Errorf("unsupported backup schema")}
 if d,err:=digestFile(backup);err!=nil||d!=manifest.SHA256{return fmt.Errorf("backup digest mismatch")}
 if err=os.MkdirAll(filepath.Dir(target),0700);err!=nil{return err}
 f,err:=os.OpenFile(target,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if err!=nil{return err}
 success:=false;defer func(){if !success{os.Remove(target)}}()
 in,err:=os.Open(backup);if err!=nil{f.Close();return err}
 _,err=io.Copy(f,in);in.Close();if err==nil{err=f.Sync()};closeErr:=f.Close();if err==nil{err=closeErr};if err!=nil{return err}
 if d,err:=digestFile(target);err!=nil||d!=manifest.SHA256{return fmt.Errorf("restored digest mismatch")}
 s,err:=Open(ctx,"sqlite",target);if err!=nil{return err};if err=s.Close();err!=nil{return err}
 success=true;return nil
}
