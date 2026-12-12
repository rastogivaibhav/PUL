package server

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "log/slog"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/sqlstore"
 "github.com/vaibhav/pul/internal/store"
)

type f07Fixture struct{calls atomic.Int32}
func(c *f07Fixture)Provider()string{return "evidence"}
func(c *f07Fixture)Health(context.Context)error{return errors.New("fixture-provider-secret")}
func(c *f07Fixture)Operations()[]model.Operation{
 ops:=[]model.Operation{}
 for _,name:=range []string{"read","deny","fail","mock","write"}{
  risk:=model.RiskRead;approval:=model.ApprovalNone
  if name=="write"{risk=model.RiskWrite;approval=model.ApprovalRequired}
  ops=append(ops,model.Operation{Name:"test.evidence."+name,Provider:"evidence",Risk:risk,ApprovalDefault:approval})
 };return ops
}
func(c *f07Fixture)Execute(_ context.Context,req model.ExecutionRequest)(map[string]any,error){
 c.calls.Add(1)
 if req.Operation=="test.evidence.fail"{return nil,errors.New("fixture-provider-secret fixture@example.invalid")}
 if req.Operation=="test.evidence.mock"{return map[string]any{"mode":"dry_run","body":"fixture-provider-secret"},nil}
 return map[string]any{"statusCode":200,"token":"fixture-provider-secret","nested":map[string]any{"email":"fixture@example.invalid"},"responseSha256":"fixture-provider-secret"},nil
}
type f07Harness struct{st StoreAPI;s *Server;c *f07Fixture;handler http.Handler}
func f07Setup(t *testing.T,mode string)*f07Harness{
 t.Helper();t.Setenv("PUL_ADMIN_TOKEN","fixture-admin");t.Setenv("PUL_REQUIRE_LIVE","");t.Setenv("PUL_RECEIPT_LIMIT","2000");t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS","")
 dir:=t.TempDir();var st StoreAPI
 if mode=="sqlite"{db,err:=sqlstore.Open(context.Background(),"sqlite",filepath.Join(dir,"state.sqlite"));if err!=nil{t.Fatal(err)};t.Cleanup(func(){db.Close()});st=db}else{db,err:=store.New(filepath.Join(dir,"state.json"));if err!=nil{t.Fatal(err)};st=db}
 for _,app:=range []string{"a","b"}{if err:=st.UpsertApp(model.App{ID:app,Status:"active",Environment:"local",TokenHash:model.HashToken("app-"+app),AllowedOperations:[]string{"test.evidence.read","test.evidence.fail","test.evidence.mock","test.evidence.write"}});err!=nil{t.Fatal(err)}}
 c:=&f07Fixture{};s:=New(st,connector.NewRegistry(c));return &f07Harness{st:st,s:s,c:c,handler:s.Handler()}
}
func(h *f07Harness) call(method,path,body,role string)*httptest.ResponseRecorder{
 req:=httptest.NewRequest(method,path,strings.NewReader(body));req.Header.Set("X-Request-ID","fixture-caller-secret")
 if role=="admin"{req.Header.Set("X-PUL-Admin-Token","fixture-admin")}else if role!=""{req.Header.Set("X-PUL-App",role);req.Header.Set("Authorization","Bearer app-"+role)}
 w:=httptest.NewRecorder();h.handler.ServeHTTP(w,req);return w
}
func(h *f07Harness) run(t *testing.T,op,key string,want int)model.ExecutionResult{
 t.Helper();b,_:=json.Marshal(model.ExecutionRequest{Operation:"test.evidence."+op,Caller:model.Caller{App:"a",Agent:"fixture-caller-secret"},Input:map[string]any{"value":"fixture-input-secret"},IdempotencyKey:key})
 w:=h.call("POST","/v1/execute",string(b),"a")
 if w.Code!=want{t.Fatalf("status=%d want=%d",w.Code,want)}
 var result model.ExecutionResult;if err:=json.Unmarshal(w.Body.Bytes(),&result);err!=nil{t.Fatal(err)};return result
}
func noFixtureLeak(t *testing.T,raw string){
 t.Helper();for _,value:=range []string{"fixture-provider-secret","fixture@example.invalid","fixture-input-secret","fixture-caller-secret","fixture-idempotency-secret"}{if strings.Contains(raw,value){t.Fatal("sensitive fixture value in evidence")}}
}
func TestF07T01ProviderBodyErrorAndLogsRedacted(t *testing.T){
 var log bytes.Buffer
 old:=slog.Default();slog.SetDefault(slog.New(slog.NewJSONHandler(&log,nil)));defer slog.SetDefault(old)
 h:=f07Setup(t,"sqlite")
 ok:=h.run(t,"read","fixture-idempotency-secret",200)
 // Caller output is intentionally available only in the authenticated result.
 if ok.Output["token"]!="fixture-provider-secret"{t.Fatal("authorized result unexpectedly removed")}
 failed:=h.run(t,"fail","fail-key",503)
 if failed.Status!=model.ExecUncertain{t.Fatal("ambiguous provider error classified incorrectly")}
 for _,id:=range []string{ok.ReceiptID,failed.ReceiptID}{rec,exists:=h.st.GetReceipt(id);if !exists{t.Fatal("receipt missing")};noFixtureLeak(t,rec.OutputSummary+" "+rec.Error)}
 w:=h.call("GET","/v1/receipts/export","","a");if w.Code!=200{t.Fatalf("export status %d",w.Code)};noFixtureLeak(t,w.Body.String())
 if w.Header().Get("Content-Type")!="application/x-ndjson"{t.Fatal("wrong export format")}
 lines:=strings.Split(strings.TrimSpace(w.Body.String()),"\n");if len(lines)!=2{t.Fatal("export count")}
 for _,line:=range lines{var rec map[string]any;if err:=json.Unmarshal([]byte(line),&rec);err!=nil{t.Fatal(err)};if rec["schemaVersion"]!=float64(1)||rec["principalId"]!="a"||rec["requestDigest"]==nil||rec["connectorVersion"]==nil{t.Fatal("missing versioned fields")}}
 legacy:=h.call("GET","/v1/receipts/"+ok.ReceiptID,"","a");noFixtureLeak(t,legacy.Body.String())
 // Caller-selected URL and request ID must not enter structured logs.
 h.call("GET","/v1/receipts/fixture-caller-secret?query=fixture-input-secret","","a")
 health:=h.call("GET","/v1/connectors/evidence","","admin");noFixtureLeak(t,health.Body.String())
 noFixtureLeak(t,log.String())
 if !strings.Contains(log.String(),"requestId"){t.Fatal("correlation absent")}
}
func TestF07T02ReceiptReadExportAndEventsRequireScope(t *testing.T){
 h:=f07Setup(t,"file");result:=h.run(t,"read","",200)
 for _,path:=range []string{"/v1/receipts/"+result.ReceiptID,"/v1/receipts/"+result.ReceiptID+"/events"}{
  for _,role:=range []string{"","b"}{w:=h.call("GET",path,"",role);if w.Code!=401&&w.Code!=403&&w.Code!=404{t.Fatalf("unauthorized receipt read: %d",w.Code)};if strings.Contains(w.Body.String(),result.ReceiptID){t.Fatal("receipt disclosed")}}
  if w:=h.call("GET",path,"","a");w.Code!=200{t.Fatal("owner denied")}
 }
 for _,path:=range []string{"/v1/receipts","/v1/receipts/export"}{
  if w:=h.call("GET",path,"","");w.Code!=401{t.Fatal("anonymous list/export")}
  if w:=h.call("GET",path,"","b");w.Code!=200||strings.Contains(w.Body.String(),result.ReceiptID){t.Fatal("cross-app list/export")}
  if w:=h.call("GET",path+"?app=a","","b");w.Code!=401{t.Fatal("scope forgery")}
 }
 if w:=h.call("GET","/v1/diagnostics","","a");w.Code!=401{t.Fatal("app read admin diagnostics")}
}
func TestF07T03AttributableTransitions(t *testing.T){
 for _,mode:=range []string{"file","sqlite"}{t.Run(mode,func(t *testing.T){
  h:=f07Setup(t,mode)
  denied:=h.run(t,"deny","deny",403)
  pending:=h.run(t,"write","approved",202)
  if w:=h.call("POST","/v1/approvals/"+pending.ApprovalID+"/approve","{}","admin");w.Code!=200{t.Fatalf("approve failed %d",w.Code)}
  failed:=h.run(t,"fail","fail",503);mock:=h.run(t,"mock","mock",200)
  for _,tc:=range []struct{id string;status model.ExecutionStatus;effect string}{{denied.ReceiptID,model.ExecFailed,"not_attempted"},{pending.ReceiptID,model.ExecCompleted,"confirmed_success"},{failed.ReceiptID,model.ExecUncertain,"attempted_unknown"},{mock.ReceiptID,model.ExecSimulated,"none_simulated"}}{
   rec,ok:=h.st.GetReceipt(tc.id);if !ok||rec.App!="a"||rec.Agent!=""||rec.InputHash==""||rec.PolicyVersion==""||rec.ConnectorVersion==""||rec.ExecutionStatus!=tc.status||rec.ProviderEffect!=tc.effect{t.Fatalf("missing or wrong attributable evidence for %s",tc.status)}
   events,err:=h.st.ReceiptEvents(tc.id);if err!=nil||len(events)<2||events[len(events)-1].Status!=tc.status{t.Fatal("transition evidence missing")}
  }
  if h.c.calls.Load()!=3{t.Fatal("denied attempt dispatched")}
 })}
}
func TestF07T04QuotaBlocksNewDispatchButAllowsTerminalUpdates(t *testing.T){
 for _,mode:=range []string{"file","sqlite"}{t.Run(mode,func(t *testing.T){
  h:=f07Setup(t,mode);t.Setenv("PUL_RECEIPT_LIMIT","1")
  pending:=h.run(t,"write","reserved",202)
  for _,key:=range []string{"new-key",""}{r:=h.run(t,"read",key,507);if r.ProviderEffect!="not_attempted"{t.Fatal("quota outcome not bounded")}}
  if h.c.calls.Load()!=0{t.Fatal("quota dispatched")}
  if w:=h.call("POST","/v1/approvals/"+pending.ApprovalID+"/approve","{}","admin");w.Code!=200{t.Fatalf("existing reservation cannot finish: %d",w.Code)}
  if h.c.calls.Load()!=1{t.Fatal("existing reservation dispatch mismatch")}
  replay:=h.run(t,"write","reserved",200);if replay.ReceiptID!=pending.ReceiptID||h.c.calls.Load()!=1{t.Fatal("quota broke idempotency")}
  if w:=h.call("GET","/v1/diagnostics","","admin");w.Code!=200||!strings.Contains(w.Body.String(),"\"admissionAvailable\":false"){t.Fatal("quota diagnostic missing")}
 })}
}
func TestF07T04ConcurrentQuotaAdmission(t *testing.T){
 for _,mode:=range []string{"file","sqlite"}{t.Run(mode,func(t *testing.T){
  h:=f07Setup(t,mode);t.Setenv("PUL_RECEIPT_LIMIT","1")
  var wg sync.WaitGroup;var wins atomic.Int32
  for i:=0;i<16;i++{wg.Add(1);go func(){defer wg.Done();req:=model.ExecutionRequest{Operation:"test.evidence.read",Caller:model.Caller{App:"a"}};_,code:=h.s.executeWithIdempotency(context.Background(),req,time.Now());if code==200{wins.Add(1)}else if code!=507{t.Errorf("unexpected status %d",code)}}()}
  wg.Wait();if wins.Load()!=1||h.c.calls.Load()!=1{t.Fatalf("quota overshoot wins=%d calls=%d",wins.Load(),h.c.calls.Load())}
 })}
}
func TestF07T05RetentionPreservesUnresolvedAndIdempotency(t *testing.T){
 for _,mode:=range []string{"file","sqlite"}{t.Run(mode,func(t *testing.T){
  h:=f07Setup(t,mode);old:=time.Now().Add(-72*time.Hour)
  for _,rec:=range []model.Receipt{
   {ID:"resolved",App:"a",Timestamp:old,ExecutionStatus:model.ExecCompleted,ProviderEffect:"confirmed_success"},
   {ID:"keyed",App:"a",Timestamp:old,ExecutionStatus:model.ExecCompleted,ProviderEffect:"confirmed_success",IdempotencyKey:"keep"},
   {ID:"uncertain",App:"a",Timestamp:old,ExecutionStatus:model.ExecUncertain,ProviderEffect:"attempted_unknown"},
   {ID:"pending",App:"a",Timestamp:old,ExecutionStatus:model.ExecApprovalRequired,ProviderEffect:"not_attempted"},
   {ID:"running",App:"a",Timestamp:old,ExecutionStatus:model.ExecInProgress,ProviderEffect:"attempted_unknown"},
  }{if err:=h.st.SaveReceipt(rec);err!=nil{t.Fatal(err)}}
  cutoff:=time.Now().Add(-48*time.Hour);payload,_:=json.Marshal(map[string]any{"before":cutoff,"confirm":true})
  if w:=h.call("POST","/v1/receipts/prune",string(payload),"a");w.Code!=401{t.Fatal("app pruned evidence")}
  if w:=h.call("POST","/v1/receipts/prune",string(payload),"admin");w.Code!=200{t.Fatal("retention failed")}
  if _,ok:=h.st.GetReceipt("resolved");ok{t.Fatal("resolved unkeyed not pruned")}
  for _,id:=range []string{"keyed","uncertain","pending","running"}{if _,ok:=h.st.GetReceipt(id);!ok{t.Fatal("protected receipt removed")};events,err:=h.st.ReceiptEvents(id);if err!=nil||len(events)!=1{t.Fatal("protected event removed")}}
  if _,ok:=h.st.ReceiptForIdempotency("a","keep");!ok{t.Fatal("idempotency mapping lost")}
 })}
}
