package sqlstore
import("context";"path/filepath";"sync";"sync/atomic";"testing";"github.com/vaibhav/pul/internal/model")
func TestF11T03SQLiteCASAndAuditRollback(t *testing.T){
 path:=filepath.Join(t.TempDir(),"state.sqlite");a,err:=Open(context.Background(),"sqlite",path);if err!=nil{t.Fatal(err)};defer a.Close()
 b,err:=Open(context.Background(),"sqlite",path);if err!=nil{t.Fatal(err)};defer b.Close()
 if err=a.UpsertApp(model.App{ID:"a",Status:"active",Environment:"local",PolicyRevision:1});err!=nil{t.Fatal(err)}
 old,_:=a.GetApp("a");change:=model.ConfigChange{AppID:"a",ExpectedRevision:1,ExpectedStateDigest:model.Digest(old),Project:"checkout",Profile:"agent",PlanDigest:"sha256:fixture",Rules:[]model.PolicyRule{},Locks:map[string]string{}}
 if _,err=a.db.Exec("CREATE TRIGGER fail_config BEFORE INSERT ON storage_events WHEN NEW.kind='config_applied' BEGIN SELECT RAISE(ABORT,'fixture'); END");err!=nil{t.Fatal(err)}
 if _,err=a.ApplyConfig(change);err==nil{t.Fatal("failed audit did not abort")}
 after,_:=a.GetApp("a");if model.Digest(after)!=model.Digest(old){t.Fatal("policy partially applied")}
 if _,err=a.db.Exec("DROP TRIGGER fail_config");err!=nil{t.Fatal(err)}
 var wins atomic.Int32;var wg sync.WaitGroup
 for _,db:=range []*Store{a,b}{wg.Add(1);go func(db *Store){defer wg.Done();if _,err:=db.ApplyConfig(change);err==nil{wins.Add(1)}}(db)}
 wg.Wait();events,err:=a.ConfigHistory("a");if err!=nil||wins.Load()!=1||len(events)!=1{t.Fatal("CAS or atomic audit failed")}
}
