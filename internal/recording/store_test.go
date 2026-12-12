package recording

import(
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "github.com/vaibhav/pul/internal/model"
)
func TestF17ScopedPersistenceReplay(t *testing.T){
 root:=t.TempDir();dir:=filepath.Join(root,"records");if err:=os.Mkdir(dir,0700);err!=nil{t.Fatal(err)}
 key:=filepath.Join(root,"key");if err:=os.WriteFile(key,[]byte(strings.Repeat("a",64)),0600);err!=nil{t.Fatal(err)}
 s,err:=Open(dir,key,Scope{"app_a","example.read","example:local"});if err!=nil{t.Fatal(err)}
 app:=model.App{ID:"app_a",Environment:"local",Status:"active",TokenHash:"test"}
 op:=model.Operation{Name:"example.read",ExecutionMode:"native",Risk:model.RiskRead}
 req:=model.ExecutionRequest{Caller:model.Caller{App:app.ID},Operation:op.Name,Connection:"example:local",Input:map[string]any{"query":"sensitive-canary"},Mode:"live"}
 binding:=model.Digest("connection-v1")
 if err=s.Capture(app,op,req,"rec_123",binding,map[string]any{"count":3,"token":"secret-canary"});err!=nil{t.Fatal(err)}
 entries,err:=os.ReadDir(dir);if err!=nil||len(entries)!=1{t.Fatal("unexpected records")}
 path:=filepath.Join(dir,entries[0].Name());raw,err:=os.ReadFile(path);if err!=nil||strings.Contains(string(raw),"canary"){t.Fatal("unsafe persistence")}
 if err=s.Capture(app,op,req,"rec_124",binding,map[string]any{"count":4});err==nil{t.Fatal("overwrote immutable record")}
 req.Mode="replay";req.FixtureNamespace=Namespace
 s,err=Open(dir,key,Scope{"app_a","example.read","example:local"});if err!=nil{t.Fatal(err)}
 r,err:=s.Replay(app,op,req,binding);if err!=nil||*r.Observation.Count!=3{t.Fatal("restart replay failed")}
 other:=app;other.ID="app_b";if _,err=s.Replay(other,op,req,binding);err==nil{t.Fatal("cross app replay")}
 changed:=op;changed.Version="v2";if _,err=s.Replay(app,changed,req,binding);err==nil{t.Fatal("drift accepted")}
 if strings.Contains(string(raw),"count")||strings.Contains(string(raw),"rec_123"){t.Fatal("plaintext record")}
 if _,err=s.Replay(app,op,req,model.Digest("connection-v2"));err==nil{t.Fatal("stale binding accepted")}
 next:=filepath.Join(root,"next");if err=os.WriteFile(next,[]byte(strings.Repeat("b",64)),0600);err!=nil{t.Fatal(err)}
 s,err=Open(dir,next,Scope{"app_a","example.read","example:local"},key);if err!=nil{t.Fatal(err)}
 if _,err=s.Replay(app,op,req,binding);err!=nil{t.Fatal("previous key replay failed")}
 tampered:=append([]byte(nil),raw...);tampered[len(tampered)/2]^=1
 if err=os.WriteFile(path,tampered,0600);err!=nil{t.Fatal(err)}
 if _,err=s.Replay(app,op,req,binding);err==nil{t.Fatal("tamper accepted")}
 if err=os.WriteFile(path,raw,0600);err!=nil{t.Fatal(err)}
 if n,err:=s.Prune(time.Now().Add(8*24*time.Hour));err!=nil||n!=1{t.Fatal("expiry purge failed",n,err)}
 if _,err=s.Replay(app,op,req,binding);err==nil{t.Fatal("expired record remained")}
 if _,err=os.Stat(path);!os.IsNotExist(err){t.Fatal("expired file still exists")}
}

func TestF17RejectLegacyRecordingAtStartup(t *testing.T){
 root:=t.TempDir();dir:=filepath.Join(root,"records");if err:=os.Mkdir(dir,0700);err!=nil{t.Fatal(err)}
 key:=filepath.Join(root,"key");if err:=os.WriteFile(key,[]byte(strings.Repeat("a",64)),0600);err!=nil{t.Fatal(err)}
 if err:=os.WriteFile(filepath.Join(dir,strings.Repeat("b",64)+".json"),[]byte(`{"observation":{"count":12}}`),0600);err!=nil{t.Fatal(err)}
 if _,err:=Open(dir,key,Scope{"app_a","example.read","example:local"});err==nil{t.Fatal("legacy plaintext accepted")}
}
