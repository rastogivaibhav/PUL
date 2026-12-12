package sqlstore

import (
 "context"
 "database/sql"
 "fmt"
 "net/url"
 "os"
 "path/filepath"
 "runtime"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
 _ "modernc.org/sqlite"
)

// SQLite local mode accepts a regular filesystem path, not an arbitrary DSN.
func sqliteDSN(path string) (string,error) {
 if path=="" || path==":memory:" || strings.HasPrefix(path,"file:") { return "",fmt.Errorf("SQLite requires a local file path") }
 abs,err:=filepath.Abs(path);if err!=nil{return "",err}
 if err:=os.MkdirAll(filepath.Dir(abs),0700);err!=nil{return "",err}
 f,err:=os.OpenFile(abs,os.O_CREATE|os.O_EXCL|os.O_RDWR,0600)
 if err==nil { if err=f.Close();err!=nil{return "",err} } else if !os.IsExist(err){return "",err}
 info,err:=os.Lstat(abs);if err!=nil{return "",err}
 if !info.Mode().IsRegular(){return "",fmt.Errorf("SQLite path is not a regular file")}
 if runtime.GOOS!="windows" && info.Mode().Perm()&0077!=0{return "",fmt.Errorf("SQLite file permissions must be owner-only")}
 path=filepath.ToSlash(abs)
 if runtime.GOOS=="windows" && !strings.HasPrefix(path,"/"){path="/"+path}
 u:=url.URL{Scheme:"file",Path:path}
 q:=u.Query();q.Add("_pragma","busy_timeout(5000)");q.Add("_pragma","foreign_keys(1)");q.Set("_txlock","immediate");u.RawQuery=q.Encode()
 return u.String(),nil
}

func (s *Store) checkSQLite(ctx context.Context) error {
 var result string
 if err:=s.db.QueryRowContext(ctx,"PRAGMA quick_check").Scan(&result);err!=nil{return err}
 if result!="ok"{return fmt.Errorf("SQLite integrity check failed")}
 rows,err:=s.db.QueryContext(ctx,"PRAGMA foreign_key_check");if err!=nil{return err}
 defer rows.Close()
 if rows.Next(){return fmt.Errorf("SQLite foreign key check failed")}
 return rows.Err()
}

func bindReceipt(tx *sql.Tx,r model.Receipt)error{
 if r.IdempotencyKey==""{return nil}
 res,err:=tx.Exec("INSERT INTO idempotency(key,receipt_id) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET receipt_id=excluded.receipt_id WHERE idempotency.receipt_id=excluded.receipt_id",idempotencyIndexKey(r.App,r.IdempotencyKey),r.ID)
 if err!=nil{return err}
 n,err:=res.RowsAffected();if err!=nil{return err};if n!=1{return fmt.Errorf("idempotency key already bound to a different receipt")};return nil
}

func appendStorageEvent(tx *sql.Tx,kind,id,status string)error{
 _,err:=tx.Exec("INSERT INTO storage_events(kind,entity_id,status,created_at) VALUES(?,?,?,?)",kind,id,status,time.Now().UTC().Format(time.RFC3339Nano))
 return err
}
