package store
import("os";"path/filepath";"testing";"github.com/vaibhav/pul/internal/model")
func TestF11T03FileAtomicRollback(t *testing.T){
 path:=filepath.Join(t.TempDir(),"state.json");db,err:=New(path);if err!=nil{t.Fatal(err)}
 if err=db.UpsertApp(model.App{ID:"a",Status:"active",Environment:"local",PolicyRevision:1});err!=nil{t.Fatal(err)}
 old,_:=db.GetApp("a");change:=model.ConfigChange{AppID:"a",ExpectedRevision:1,ExpectedStateDigest:model.Digest(old),Project:"checkout",Profile:"agent",PlanDigest:"sha256:fixture",Rules:[]model.PolicyRule{},Locks:map[string]string{}}
 if err=os.Mkdir(path+".tmp",0700);err!=nil{t.Fatal(err)}
 if _,err=db.ApplyConfig(change);err==nil{t.Fatal("fault not detected")}
 after,_:=db.GetApp("a");events,_:=db.ConfigHistory("a");if model.Digest(after)!=model.Digest(old)||len(events)!=0{t.Fatal("partial config write")}
 if err=os.Remove(path+".tmp");err!=nil{t.Fatal(err)}
 if _,err=db.ApplyConfig(change);err!=nil{t.Fatal(err)}
 reopened,err:=New(path);if err!=nil{t.Fatal(err)};events,err=reopened.ConfigHistory("a");after,_=reopened.GetApp("a");if err!=nil||len(events)!=1||after.PolicyRevision!=2||after.ConnectorLocks==nil{t.Fatal("audit/revision did not survive restart")}
}
