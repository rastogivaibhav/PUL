package sqlstore

import (
 "context"
 "encoding/json"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

// Opt-in: old and candidate driver binaries share a synthetic persistent DB.
func TestDependencyUpgradeDatabase(t *testing.T) {
 dir:=os.Getenv("PUL_UPGRADE_FIXTURE")
 mode:=os.Getenv("PUL_UPGRADE_MODE")
 if dir==""&&mode==""{t.Skip("cross-version fixture only")}
 if dir==""{t.Fatal("missing fixture directory")}
 ctx:=context.Background()
 db:=filepath.Join(dir,"state.sqlite")
 if mode=="seed"{
  if _,err:=os.Stat(db);!os.IsNotExist(err){t.Fatal("fixture must be new")}
 }else if _,err:=os.Stat(db);err!=nil{t.Fatal(err)}
 s,err:=Open(ctx,"sqlite",db);if err!=nil{t.Fatal(err)}
 defer s.Close()
 snapshot:=func() []byte {
  t.Helper()
  tables,err:=s.db.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
  if err!=nil{t.Fatal(err)}
  names:=[]string{}
  for tables.Next(){var name string;if err:=tables.Scan(&name);err!=nil{t.Fatal(err)};names=append(names,name)}
  if err:=tables.Err();err!=nil{t.Fatal(err)};tables.Close()
  all:=map[string][]string{}
  for _,name:=range names{
   rows,err:=s.db.Query("SELECT * FROM \""+strings.ReplaceAll(name,"\"","\"\"")+"\"")
   if err!=nil{t.Fatal(err)}
   cols,err:=rows.Columns();if err!=nil{t.Fatal(err)}
   values:=[]string{}
   for rows.Next(){
    v:=make([]any,len(cols));ptr:=make([]any,len(cols));for i:=range v{ptr[i]=&v[i]}
    if err:=rows.Scan(ptr...);err!=nil{t.Fatal(err)}
    raw,err:=json.Marshal(v);if err!=nil{t.Fatal(err)};values=append(values,string(raw))
   }
   if err:=rows.Err();err!=nil{t.Fatal(err)};rows.Close()
   sort.Strings(values);all[name]=values
  }
  raw,err:=json.Marshal(all);if err!=nil{t.Fatal(err)};return raw
 }
 write:=func(name string){t.Helper();if err:=os.WriteFile(filepath.Join(dir,name),snapshot(),0600);err!=nil{t.Fatal(err)}}
 compare:=func(name string){t.Helper();raw,err:=os.ReadFile(filepath.Join(dir,name));if err!=nil{t.Fatal(err)};if string(raw)!=string(snapshot()){t.Fatal("logical database contents changed: "+name)}}
 check:=func(id string){
  t.Helper()
  a,ok:=s.GetApp("app");if !ok||a.TokenHash!=model.HashToken("fixture")||a.Status!="active"{t.Fatal("app lost")}
  r,ok:=s.ReceiptForIdempotency("app",id);if !ok||r.ID!="receipt-"+id||r.ExecutionStatus!=model.ExecApprovalRequired{t.Fatal("receipt or idempotency lost")}
  p,ok:=s.GetApproval("approval-"+id);if !ok||p.Status!="pending"||p.ReceiptID!=r.ID{t.Fatal("approval lost")}
 }
 insert:=func(id string){
  t.Helper()
  now:=time.Date(2026,12,14,0,0,0,0,time.UTC)
  r:=model.Receipt{ID:"receipt-"+id,App:"app",IdempotencyKey:id,Operation:"test.read",ExecutionStatus:model.ExecApprovalRequired,Timestamp:now}
  p:=model.ApprovalRequest{ID:"approval-"+id,App:"app",ReceiptID:r.ID,Status:"pending",CreatedAt:now}
  if err:=s.SaveApprovalAndReceipt(p,r);err!=nil{t.Fatal(err)}
 }
 switch mode{
 case "seed":
  if err:=s.UpsertApp(model.App{ID:"app",Status:"active",TokenHash:model.HashToken("fixture")});err!=nil{t.Fatal(err)}
  insert("old");check("old");write("old.json")
 case "upgrade":
  compare("old.json");check("old");insert("new");check("new");write("new.json")
 case "rollback":
  compare("new.json");check("old");check("new")
 default:t.Fatal("invalid fixture mode")
 }
 var version string
 if err:=s.db.QueryRow("SELECT sqlite_version()").Scan(&version);err!=nil{t.Fatal(err)}
 if err:=s.checkSQLite(ctx);err!=nil{t.Fatal(err)}
 t.Logf("PUL_UPGRADE mode=%s sqlite=%s logical integrity verified",mode,version)
}
