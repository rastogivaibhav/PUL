package recording

import(
 "os"
 "path/filepath"
 "strings"
 "testing"
 "github.com/vaibhav/pul/internal/model"
)
func TestF17ScopedPersistenceReplay(t *testing.T){
 root:=t.TempDir();dir:=filepath.Join(root,"records");if err:=os.Mkdir(dir,0700);err!=nil{t.Fatal(err)}
 key:=filepath.Join(root,"key");if err:=os.WriteFile(key,[]byte(strings.Repeat("a",64)),0600);err!=nil{t.Fatal(err)}
 s,err:=Open(dir,key,Scope{"app_a","example.read","example:local"});if err!=nil{t.Fatal(err)}
 app:=model.App{ID:"app_a",Environment:"local",Status:"active",TokenHash:"test"}
 op:=model.Operation{Name:"example.read",ExecutionMode:"native",Risk:model.RiskRead}
 req:=model.ExecutionRequest{Caller:model.Caller{App:app.ID},Operation:op.Name,Connection:"example:local",Input:map[string]any{"query":"sensitive-canary"},Mode:"live"}
 if err=s.Capture(app,op,req,"rec_123",map[string]any{"count":3,"token":"secret-canary"});err!=nil{t.Fatal(err)}
 entries,err:=os.ReadDir(dir);if err!=nil||len(entries)!=1{t.Fatal("unexpected records")}
 path:=filepath.Join(dir,entries[0].Name());raw,err:=os.ReadFile(path);if err!=nil||strings.Contains(string(raw),"canary"){t.Fatal("unsafe persistence")}
 if err=s.Capture(app,op,req,"rec_124",map[string]any{"count":4});err==nil{t.Fatal("overwrote immutable record")}
 req.Mode="replay";req.FixtureNamespace=Namespace
 s,err=Open(dir,key,Scope{"app_a","example.read","example:local"});if err!=nil{t.Fatal(err)}
 r,err:=s.Replay(app,op,req);if err!=nil||*r.Observation.Count!=3{t.Fatal("restart replay failed")}
 other:=app;other.ID="app_b";if _,err=s.Replay(other,op,req);err==nil{t.Fatal("cross app replay")}
 changed:=op;changed.Version="v2";if _,err=s.Replay(app,changed,req);err==nil{t.Fatal("drift accepted")}
 raw=[]byte(strings.Replace(string(raw),"\"count\":3","\"count\":4",1));if err=os.WriteFile(path,raw,0600);err!=nil{t.Fatal(err)}
 if _,err=s.Replay(app,op,req);err==nil{t.Fatal("tamper accepted")}
}
