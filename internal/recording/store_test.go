package recording

import(
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "sync"
 "sync/atomic"
 "github.com/vaibhav/pul/internal/model"
)
func TestF17ScopedPersistenceReplay(t *testing.T){
 root:=t.TempDir();dir:=filepath.Join(root,"records");if err:=os.Mkdir(dir,0700);err!=nil{t.Fatal(err)}
 key:=filepath.Join(root,"key");if err:=os.WriteFile(key,[]byte(strings.Repeat("a",64)),0600);err!=nil{t.Fatal(err)}
 s,err:=Open(dir,key,Scope{"app_a","example.read","example:local"});if err!=nil{t.Fatal(err)};defer func(){s.Close()}()
 app:=model.App{ID:"app_a",Environment:"local",Status:"active",TokenHash:"test"}
 op:=model.Operation{Name:"example.read",ExecutionMode:"native",Risk:model.RiskRead}
 req:=model.ExecutionRequest{Caller:model.Caller{App:app.ID},Operation:op.Name,Connection:"example:local",Input:map[string]any{"query":"sensitive-canary"},Mode:"live"}
 binding:=model.Digest("connection-v1")
 if err=s.Capture(app,op,req,"rec_123",binding,map[string]any{"count":3,"token":"secret-canary"});err!=nil{t.Fatal(err)}
 entries,err:=os.ReadDir(dir);if err!=nil||len(entries)!=2{t.Fatal("unexpected records")}
 path:=filepath.Join(dir,s.requestKey(s.key,req,op,binding)+".json");raw,err:=os.ReadFile(path);if err!=nil||strings.Contains(string(raw),"canary"){t.Fatal("unsafe persistence")}
 if err=s.Capture(app,op,req,"rec_124",binding,map[string]any{"count":4});err==nil{t.Fatal("overwrote immutable record")}
 req.Mode="replay";req.FixtureNamespace=Namespace
 if err=s.Close();err!=nil{t.Fatal(err)}
 s,err=Open(dir,key,Scope{"app_a","example.read","example:local"});if err!=nil{t.Fatal(err)}
 r,err:=s.Replay(app,op,req,binding);if err!=nil||*r.Observation.Count!=3{t.Fatal("restart replay failed")}
 other:=app;other.ID="app_b";if _,err=s.Replay(other,op,req,binding);err==nil{t.Fatal("cross app replay")}
 changed:=op;changed.Version="v2";if _,err=s.Replay(app,changed,req,binding);err==nil{t.Fatal("drift accepted")}
 if strings.Contains(string(raw),"count")||strings.Contains(string(raw),"rec_123"){t.Fatal("plaintext record")}
 if _,err=s.Replay(app,op,req,model.Digest("connection-v2"));err==nil{t.Fatal("stale binding accepted")}
 next:=filepath.Join(root,"next");if err=os.WriteFile(next,[]byte(strings.Repeat("b",64)),0600);err!=nil{t.Fatal(err)}
 if err=s.Close();err!=nil{t.Fatal(err)}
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

func TestF17ConcurrentRecordingLeaseAndReplay(t *testing.T){
 root:=t.TempDir();dir:=filepath.Join(root,"records");if err:=os.Mkdir(dir,0700);err!=nil{t.Fatal(err)}
 key:=filepath.Join(root,"key");if err:=os.WriteFile(key,[]byte(strings.Repeat("c",64)),0600);err!=nil{t.Fatal(err)}
 scope:=Scope{"app_a","example.read","example:local"};s,err:=Open(dir,key,scope);if err!=nil{t.Fatal(err)};defer s.Close()
 if other,err:=Open(dir,key,scope);err==nil{other.Close();t.Fatal("second process lease admitted")}
 app:=model.App{ID:"app_a",Environment:"local",Status:"active",TokenHash:"test"}
 op:=model.Operation{Name:"example.read",ExecutionMode:"native",Risk:model.RiskRead}
 req:=model.ExecutionRequest{Caller:model.Caller{App:app.ID},Operation:op.Name,Connection:"example:local",Input:map[string]any{"query":"same"},Mode:"live"}
 binding:=model.Digest("connection-v1");var wg sync.WaitGroup;var wins atomic.Int32
 for i:=0;i<16;i++{wg.Add(1);go func(){defer wg.Done();if s.Capture(app,op,req,"rec_123",binding,map[string]any{"count":7})==nil{wins.Add(1)}}()};wg.Wait()
 if wins.Load()!=1{t.Fatal("record was not immutable")}
 req.Mode="replay";req.FixtureNamespace=Namespace
 for i:=0;i<16;i++{wg.Add(1);go func(){defer wg.Done();r,e:=s.Replay(app,op,req,binding);if e!=nil||r.Observation.Count==nil||*r.Observation.Count!=7{t.Error("concurrent replay failed")}}()};wg.Wait()
 if err=s.Close();err!=nil{t.Fatal(err)};if _,err=s.Replay(app,op,req,binding);err==nil{t.Fatal("closed store usable")}
 next,err:=Open(dir,key,scope);if err!=nil{t.Fatal(err)};defer next.Close()
 if _,err=next.Replay(app,op,req,binding);err!=nil{t.Fatal("lease recovery failed")}
}
