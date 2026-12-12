package server
import(
 "encoding/json"
 "testing"
 "github.com/vaibhav/pul/internal/fixtures"
 "github.com/vaibhav/pul/internal/model"
)
func f13Fixture(t *testing.T,h *f05Harness,app,namespace,query string,fail bool)fixtures.Fixture{
 t.Helper();op,ok:=findOp(h.s.reg.Operations(),"repo.github.search_code");if !ok{t.Fatal("operation missing")}
 in:=map[string]any{"query":query};count:=2
 f:=fixtures.Fixture{Version:1,App:app,Namespace:namespace,Operation:op.Name,ConnectorVersion:model.Digest(op),RequestDigest:fixtures.Key(op,namespace,in),Input:in,Response:fixtures.Response{Count:&count,IDs:[]string{"fixture-one","fixture-two"}},Status:"success",Source:"synthetic",Sanitized:true}
 if fail{f.Status="failure";f.ErrorCode="fixture_timeout";f.Response=fixtures.Response{}}
 return f
}
func f13Load(t *testing.T,h *f05Harness,rows ...fixtures.Fixture){
 t.Helper();raw,_:=json.Marshal(rows);c,err:=fixtures.Parse(raw,h.s.reg.Operations());if err!=nil{t.Fatal(err)};h.s.EnableFixtures(c)
}
func f13Call(t *testing.T,h *f05Harness,mode,ns,query,key string,want int)model.ExecutionResult{
 t.Helper();b,_:=json.Marshal(model.ExecutionRequest{Operation:"repo.github.search_code",Connection:"github:work",Caller:model.Caller{App:"a"},Input:map[string]any{"query":query},Mode:mode,FixtureNamespace:ns,IdempotencyKey:key})
 w:=h.call("/v1/execute",string(b),"app");var out model.ExecutionResult
 if json.Unmarshal(w.Body.Bytes(),&out)!=nil||w.Code!=want{t.Fatalf("unexpected status %d wanted %d",w.Code,want)}
 return out
}
func TestF13T01T03DeterministicOfflineReplay(t *testing.T){
 for _,sqlite:=range []bool{false,true}{
  h:=f05Setup(t,sqlite);f:=f13Fixture(t,h,"a","suite","fixture",false);f13Load(t,h,f)
  // Remove broker entirely. A replay cannot depend on credential resolution.
  h.s.connections=nil
  for _,mode:=range []string{"mock","replay"}{
   first:=f13Call(t,h,mode,"suite","fixture","",200);second:=f13Call(t,h,mode,"suite","fixture","",200)
   if first.Status!=model.ExecSimulated||first.ProviderEffect!="none_simulated"||first.Mode!=mode||model.Digest(first.Output)!=model.Digest(second.Output)||h.calls.Load()!=0{t.Fatal("non-deterministic result or connector invoked")}
   rec,ok:=h.st.GetReceipt(first.ReceiptID);if !ok||rec.ExecutionStatus!=model.ExecSimulated||rec.Mode!=mode||rec.ProviderEffect!="none_simulated"{t.Fatal("simulation evidence wrong")}
  }
 }
}
func TestF13T02MissingMismatchAndPolicyFailClosed(t *testing.T){
 h:=f05Setup(t,true);f13Load(t,h,f13Fixture(t,h,"a","suite","fixture",false),f13Fixture(t,h,"b","suite","foreign",false))
 for _,pair:=range [][2]string{{"suite","missing"},{"other","fixture"},{"suite","foreign"}}{out:=f13Call(t,h,"replay",pair[0],pair[1],"",404);if out.Status!=model.ExecFailed||out.ErrorCode!="fixture_missing"||out.ProviderEffect!="not_attempted"{t.Fatal("missing or foreign fixture accepted")}}
 if out:=f13Call(t,h,"live","suite","fixture","",400);out.Status!=model.ExecFailed{t.Fatal("fixture namespace accepted in live")}
 app,_:=h.st.GetApp("a");app.PolicyRules=[]model.PolicyRule{};if err:=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 f13Call(t,h,"replay","suite","fixture","",403);if h.calls.Load()!=0{t.Fatal("live fallback")}
}
func TestF13T04MockFailureAndDuplicate(t *testing.T){
 h:=f05Setup(t,true);f13Load(t,h,f13Fixture(t,h,"a","suite","fail",true))
 first:=f13Call(t,h,"mock","suite","fail","key",422);second:=f13Call(t,h,"mock","suite","fail","key",422)
 if first.Status!=model.ExecSimulated||first.Mode!="mock"||first.ErrorCode!="fixture_timeout"||second.ErrorCode!=first.ErrorCode||second.ReceiptID!=first.ReceiptID||h.calls.Load()!=0{t.Fatal("failure or duplicate misrepresented")}
}
func TestF13T05LiveReservationAndCredentialIsolation(t *testing.T){
 h:=f05Setup(t,true);f13Load(t,h,f13Fixture(t,h,"a","suite","fixture",false))
 // Actual runtime live path with controlled connector, not an external API.
 live:=f13Call(t,h,"live","","fixture","same-key",200)
 if live.Status!=model.ExecCompleted||h.calls.Load()!=1{t.Fatal("live characterization failed")}
 replay:=f13Call(t,h,"replay","suite","fixture","same-key",409);if replay.Status!=model.ExecFailed||h.calls.Load()!=1{t.Fatal("reused live reservation")}
 h.s.connections=nil
 sim:=f13Call(t,h,"replay","suite","fixture","simulation-key",200)
 if sim.Status!=model.ExecSimulated||h.calls.Load()!=1{t.Fatal("simulation required credentials")}
 live=f13Call(t,h,"live","","fixture","simulation-key",409);if live.Status!=model.ExecFailed||h.calls.Load()!=1{t.Fatal("live reused simulation reservation")}
}
