package sqlstore

import(
 "context"
 "database/sql"
 "encoding/json"
 "os"
 "path/filepath"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/store"
)

func openF02(t *testing.T,path string)*Store{t.Helper();s,err:=Open(context.Background(),"sqlite",path);if err!=nil{t.Fatal(err)};return s}

func TestF02RestartAndCompetingWriters(t *testing.T){
 ctx:=context.Background();path:=filepath.Join(t.TempDir(),"pul.sqlite")
 s:=openF02(t,path)
 r:=model.Receipt{ID:"r",App:"a",IdempotencyKey:"k",Operation:"test.read",ExecutionStatus:model.ExecApprovalRequired,Timestamp:time.Now()}
 a:=model.ApprovalRequest{ID:"p",App:"a",ReceiptID:"r",Status:"pending",CreatedAt:time.Now()}
 if err:=s.SaveApprovalAndReceipt(a,r);err!=nil{t.Fatal(err)}
 if _,_,err:=s.ReserveIdempotency("a","pending","reservation","test.write","hash");err!=nil{t.Fatal(err)}
 if err:=s.Close();err!=nil{t.Fatal(err)}
 s=openF02(t,path);defer s.Close()
 if got,ok:=s.GetApproval("p");!ok||got.Status!="pending"{t.Fatal("approval lost")}
 if got,ok:=s.ReceiptForIdempotency("a","pending");!ok||got.ID!="reservation"||got.ExecutionStatus!=model.ExecInProgress{t.Fatal("reservation lost")}
 var events int;if err:=s.db.QueryRowContext(ctx,"SELECT COUNT(*) FROM storage_events").Scan(&events);err!=nil||events!=3{t.Fatalf("events=%d err=%v",events,err)}
 second:=openF02(t,path);defer second.Close()
 var wg sync.WaitGroup;var wins atomic.Int32
 for i,db:=range []*Store{s,second}{wg.Add(1);go func(i int,db *Store){defer wg.Done();_,exists,err:=db.ReserveIdempotency("a","same",[]string{"r1","r2"}[i],"test.read","hash");if err!=nil{t.Error(err);return};if !exists{wins.Add(1)}}(i,db)}
 wg.Wait();if wins.Load()!=1{t.Fatalf("writers=%d",wins.Load())}
 if err:=s.SaveReceipt(model.Receipt{ID:"different",App:"a",IdempotencyKey:"same"});err==nil{t.Fatal("idempotency overwrite accepted")}
 if _,ok:=s.GetReceipt("different");ok{t.Fatal("failed transaction persisted receipt")}
}

func TestF02CorruptAndUnsupportedSchema(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir();path:=filepath.Join(dir,"bad.sqlite")
 if err:=os.WriteFile(path,[]byte("not a database"),0600);err!=nil{t.Fatal(err)}
 if s,err:=Open(ctx,"sqlite",path);err==nil{s.Close();t.Fatal("corrupt database accepted")}
 if s,err:=Open(ctx,"sqlite",dir);err==nil{s.Close();t.Fatal("directory accepted")}
 path=filepath.Join(dir,"future.sqlite");s:=openF02(t,path)
 if _,err:=s.db.Exec("INSERT INTO pul_schema_migrations(version,applied_at) VALUES('9999_future.sql','future')");err!=nil{t.Fatal(err)}
 s.Close()
 if s,err:=Open(ctx,"sqlite",path);err==nil{s.Close();t.Fatal("future schema accepted")}
}

func TestF02ImportRollbackAndBackupRestore(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir();src:=filepath.Join(dir,"old.json");path:=filepath.Join(dir,"pul.sqlite")
 a:=model.App{ID:"a",Status:"active",TokenHash:model.HashToken("fixture")}
 r:=model.Receipt{ID:"r",App:"a",Operation:"test.read",IdempotencyKey:"k",ExecutionStatus:model.ExecCompleted,Timestamp:time.Now().UTC()}
 old:=store.State{Apps:map[string]model.App{"a":a},Receipts:map[string]model.Receipt{"r":r},Approvals:map[string]model.ApprovalRequest{},Idempotency:map[string]string{"k":"r"}}
 raw,_:=json.Marshal(old);if err:=os.WriteFile(src,raw,0600);err!=nil{t.Fatal(err)}
 s:=openF02(t,path);defer s.Close()
 // Fault injection after initial inserts: the entire import must roll back.
 if _,err:=s.db.Exec("CREATE TRIGGER fail_import BEFORE INSERT ON receipts BEGIN SELECT RAISE(ABORT,'fixture failure'); END");err!=nil{t.Fatal(err)}
 if err:=s.ImportJSON(ctx,src);err==nil{t.Fatal("fault did not abort import")}
 if len(s.ListApps())!=0||len(s.ListReceipts())!=0{t.Fatal("partial import")}
 for _,p:=range []string{src,src+".pul-f02.bak"}{got,err:=os.ReadFile(p);if err!=nil||string(got)!=string(raw){t.Fatal("source or backup changed")}}
 if _,err:=s.db.Exec("DROP TRIGGER fail_import");err!=nil{t.Fatal(err)}
 if err:=s.ImportJSON(ctx,src);err!=nil{t.Fatal(err)}
 if !s.HasImported(ctx,src){t.Fatal("import provenance missing")}
 if err:=s.ImportJSON(ctx,src);err!=nil{t.Fatal(err)}
 backup:=filepath.Join(dir,"backup.sqlite")
 if err:=s.Backup(ctx,backup);err!=nil{t.Fatal(err)}
 target:=filepath.Join(dir,"restored.sqlite")
 if err:=Restore(ctx,backup,target);err!=nil{t.Fatal(err)}
 restored:=openF02(t,target);defer restored.Close()
 if got,ok:=restored.GetApp("a");!ok||got.TokenHash!=a.TokenHash{t.Fatal("restored identity mismatch")}
 if got,ok:=restored.ReceiptForIdempotency("a","k");!ok||got.ID!="r"{t.Fatal("restored receipt mismatch")}
 if err:=Restore(ctx,backup,target);err==nil{t.Fatal("restore overwrote existing DB")}
 f,err:=os.OpenFile(backup,os.O_APPEND|os.O_WRONLY,0600);if err!=nil{t.Fatal(err)};f.WriteString("tamper");f.Close()
 if err:=Restore(ctx,backup,filepath.Join(dir,"tampered.sqlite"));err==nil{t.Fatal("tampered backup accepted")}
}

func TestF02ExistingSchemaUpgradeRollsBack(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.sqlite")
	dsn, err := sqliteDSN(path)
	if err != nil { t.Fatal(err) }
	db, err := sql.Open("sqlite", dsn)
	if err != nil { t.Fatal(err) }
	initial, err := migrationFS.ReadFile("migrations/0001_core.sql")
	if err != nil { t.Fatal(err) }
	if _, err := db.Exec(string(initial)); err != nil { t.Fatal(err) }
	if _, err := db.Exec("CREATE TABLE pul_schema_migrations(version TEXT PRIMARY KEY, applied_at TEXT NOT NULL); INSERT INTO pul_schema_migrations VALUES('0001_core.sql','fixture')"); err != nil { t.Fatal(err) }
	receipt := model.Receipt{ID:"prior", App:"a", Operation:"test.read", IdempotencyKey:"same", ExecutionStatus:model.ExecCompleted, Timestamp:time.Now().UTC()}
	if _, err := db.Exec("INSERT INTO receipts(id,json,ts,idempotency_key) VALUES(?,?,?,?)", receipt.ID, encode(receipt), receipt.Timestamp.Format(time.RFC3339Nano), receipt.IdempotencyKey); err != nil { t.Fatal(err) }
	if _, err := db.Exec("INSERT INTO idempotency(key,receipt_id) VALUES(?,?),(?,?)", idempotencyIndexKey("a","same"),"prior","orphan","missing"); err != nil { t.Fatal(err) }
	db.Close()
	// The new foreign key rejects an inconsistent legacy index; DDL must roll back too.
	if s, err := Open(ctx,"sqlite",path); err == nil { s.Close(); t.Fatal("inconsistent old schema migrated") }
	db, err = sql.Open("sqlite",dsn)
	if err != nil { t.Fatal(err) }
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM idempotency").Scan(&count); err != nil || count != 2 { t.Fatalf("old index lost: %d %v",count,err) }
	if err := db.QueryRow("SELECT COUNT(*) FROM pul_schema_migrations").Scan(&count); err != nil || count != 1 { t.Fatalf("partial schema migration: %d %v",count,err) }
	// Simulate explicit operator repair of the invalid orphan in this disposable fixture.
	if _, err := db.Exec("DELETE FROM idempotency WHERE key='orphan'"); err != nil { t.Fatal(err) }
	db.Close()
	s := openF02(t,path)
	defer s.Close()
	if got, ok := s.ReceiptForIdempotency("a","same"); !ok || got.ID != "prior" { t.Fatal("valid pre-upgrade receipt lost") }
	if err := s.db.QueryRow("SELECT COUNT(*) FROM pul_schema_migrations").Scan(&count); err != nil || count != 2 { t.Fatalf("schema not upgraded: %d %v",count,err) }
}
