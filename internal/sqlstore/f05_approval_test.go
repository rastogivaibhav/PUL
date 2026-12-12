package sqlstore
import("context";"path/filepath";"sync";"sync/atomic";"testing";"time";"github.com/vaibhav/pul/internal/model")
func TestF05AtomicApprovalClaimAcrossConnections(t *testing.T){
 ctx:=context.Background();path:=filepath.Join(t.TempDir(),"state.sqlite")
 s,err:=Open(ctx,"sqlite",path);if err!=nil{t.Fatal(err)};defer s.Close()
 other,err:=Open(ctx,"sqlite",path);if err!=nil{t.Fatal(err)};defer other.Close()
 now:=time.Now().UTC();a:=model.ApprovalRequest{ID:"apr",ReceiptID:"rec",App:"a",Operation:"test.write",Status:"pending",CreatedAt:now,ExpiresAt:now.Add(time.Minute),PolicyVersion:"policy",ConnectorVersion:"connector",ConnectionVersion:"connection",IdempotencyKey:"key",Input:map[string]any{"value":"fixture"}}
 a.RequestDigest=a.Binding()
 rec:=model.Receipt{ID:a.ReceiptID,ApprovalID:a.ID,App:a.App,Operation:a.Operation,Timestamp:now,ExecutionStatus:model.ExecApprovalRequired,ProviderEffect:"not_attempted",InputHash:model.RequestFingerprint(a.Request()),PolicyVersion:a.PolicyVersion,IdempotencyKey:a.IdempotencyKey}
 if err:=s.SaveApprovalAndReceipt(a,rec);err!=nil{t.Fatal(err)}
 next:=a;next.Status="approved";next.DecidedAt=&now;next.DecisionBy="local-operator-token"
 rec.ExecutionStatus=model.ExecInProgress;rec.ProviderEffect="attempted_unknown"
 // A receipt write failure must roll back the approval claim as well.
 if _,err:=s.db.Exec("CREATE TRIGGER fail_claim BEFORE UPDATE ON receipts BEGIN SELECT RAISE(ABORT,'fixture failure'); END");err!=nil{t.Fatal(err)}
 if err:=s.ClaimApproval(a,next,rec);err==nil{t.Fatal("fault injection did not abort")}
 if got,ok:=s.GetApproval(a.ID);!ok||got.Status!="pending"{t.Fatal("approval partially consumed")}
 if got,ok:=s.GetReceipt(rec.ID);!ok||got.ExecutionStatus!=model.ExecApprovalRequired{t.Fatal("receipt partially dispatched")}
 if _,err:=s.db.Exec("DROP TRIGGER fail_claim");err!=nil{t.Fatal(err)}
 var wg sync.WaitGroup;var wins atomic.Int32
 for _,db:=range []*Store{s,other}{wg.Add(1);go func(db *Store){defer wg.Done();if db.ClaimApproval(a,next,rec)==nil{wins.Add(1)}}(db)}
 wg.Wait();if wins.Load()!=1{t.Fatalf("claims=%d",wins.Load())}
 if got,ok:=s.GetReceipt(rec.ID);!ok||got.ExecutionStatus!=model.ExecInProgress{t.Fatal("dispatch intent missing")}
}
