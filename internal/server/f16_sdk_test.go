package server
import(
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "os/exec"
 "path/filepath"
 "sync"
 "strings"
 "sync/atomic"
 "testing"
 "time"
 "github.com/vaibhav/pul/internal/model"
 pulclient "github.com/vaibhav/pul/sdk/go"
)
func f16Harness(t *testing.T)(*f05Harness,string,*httptest.Server){
 t.Helper();h:=f05Setup(t,true);app,_:=h.st.GetApp("a");token:=model.GenerateToken();app.TokenHash=model.HashToken(token);if err:=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 srv:=httptest.NewServer(h.s.Handler());t.Cleanup(srv.Close);return h,token,srv
}
func TestF16T02NormalizedAndLegacyIdentity(t *testing.T){
 h,token,srv:=f16Harness(t);_ = srv
 call:=func(body string)*httptest.ResponseRecorder{r:=httptest.NewRequest("POST","/v1/execute",stringsReader(body));r.Header.Set("X-PUL-App","a");r.Header.Set("Authorization","Bearer "+token);w:=httptest.NewRecorder();h.s.Handler().ServeHTTP(w,r);return w}
 normalized:=`{"operation":"repo.github.search_code","connection":"github:work","input":{"query":"fixture"},"mode":"live","idempotencyKey":"a"}`
 if w:=call(normalized);w.Code!=200{t.Fatal("normalized request rejected")}
 if w:=call(`{"operation":"repo.github.search_code","connection":"github:work","input":{"query":"fixture"},"caller":{"app":"b"},"mode":"live"}`);w.Code!=401||h.calls.Load()!=1{t.Fatal("forged legacy caller accepted")}
 if w:=call(`{"operation":"repo.github.search_code","connection":"github:work","input":{"query":"fixture"},"caller":{"app":"a"},"mode":"live"}`);w.Code!=200||h.calls.Load()!=2{t.Fatal("matching legacy request rejected")}
}
func stringsReader(s string)*strings.Reader{return strings.NewReader(s)}
func TestF16ScopedPendingCancel(t *testing.T){
 h,token,srv:=f16Harness(t);ctx:=context.Background();c,err:=pulclient.New(srv.URL,"a",token);if err!=nil{t.Fatal(err)}
 p,err:=c.Execute(ctx,"repo.github.create_issue","github:work",map[string]any{"owner":"Example","repo":"Checkout","title":"fixture"},"cancel-key");if err!=nil||p.Status!="approval_required"{t.Fatal("pending creation failed")}
 otherToken:=model.GenerateToken();if err=h.st.UpsertApp(model.App{ID:"b",Status:"active",Environment:"local",TokenHash:model.HashToken(otherToken)});err!=nil{t.Fatal(err)}
 b,_:=pulclient.New(srv.URL,"b",otherToken);if _,err=b.Execution(ctx,p.ReceiptID);err==nil{t.Fatal("foreign execution read")}
 foreign,err:=b.Cancel(ctx,p.ReceiptID);if err!=nil||foreign.HTTPStatus!=404{t.Fatal("foreign cancellation not denied")}
 var wins atomic.Int32;var wg sync.WaitGroup
 for i:=0;i<8;i++{wg.Add(1);go func(){defer wg.Done();r,err:=c.Cancel(ctx,p.ReceiptID);if err!=nil{t.Error("cancel failed");return};if r.Status=="cancelled"&&r.HTTPStatus==200{wins.Add(1)}else if r.HTTPStatus!=409{t.Error("unexpected concurrent result")}}()};wg.Wait()
 if wins.Load()!=1||h.calls.Load()!=0{t.Fatal("non-atomic cancellation or dispatch")}
 if w:=h.decide(p.ApprovalID,"approve","{}","admin");w.Code!=409{t.Fatal("cancelled approval dispatched")}
 final,err:=c.Execution(ctx,p.ReceiptID);if err!=nil||final.Status!="cancelled"||final.ProviderEffect!="not_attempted"{t.Fatal("cancelled evidence missing")}
}
func f16External(t *testing.T,language,endpoint,token string,args ...string)pulclient.Result{
 t.Helper();var tool,path string
 switch language{case "python":tool="python3";path="../../sdk/python/example_fixture.py";case "typescript":tool="node";path="../../sdk/typescript/example_fixture.cjs";default:t.Fatal("unknown SDK")}
 abs,err:=filepath.Abs(path);if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,tool,append([]string{abs},args...)...);cmd.Env=append(os.Environ(),"F16_TEST_URL="+endpoint,"F16_TEST_TOKEN="+token)
 raw,err:=cmd.Output();if err!=nil{t.Fatalf("%s fixture SDK failed",language)}
 var result pulclient.Result;if json.Unmarshal(raw,&result)!=nil{t.Fatal("invalid SDK result")};return result
}
func TestF16T01AllSDKsSharedReceipt(t *testing.T){
 if os.Getenv("PUL_F16_SDK_TEST")!="true"{t.Skip("cross-language SDKs built in dedicated F16 workflow")}
 h,token,srv:=f16Harness(t);ctx:=context.Background();goClient,err:=pulclient.New(srv.URL,"a",token);if err!=nil{t.Fatal(err)}
 goResult,err:=goClient.Execute(ctx,"repo.github.create_issue","github:work",map[string]any{"owner":"Example","repo":"Checkout","title":"fixture"},"f16-shared");if err!=nil||goResult.Status!="approval_required"||goResult.ReceiptID==""{t.Fatal("Go pending failed")}
 for _,lang:=range []string{"python","typescript"}{
  result:=f16External(t,lang,srv.URL,token,"pending")
  if result.Status!=goResult.Status||result.ReceiptID!=goResult.ReceiptID||result.ApprovalID!=goResult.ApprovalID||result.ProviderEffect!=goResult.ProviderEffect||result.Mode!=goResult.Mode{t.Fatal("SDK contract diverged")}
 }
 if h.calls.Load()!=0{t.Fatal("pending SDK write dispatched")}
 if w:=h.decide(goResult.ApprovalID,"approve","{}","admin");w.Code!=200{t.Fatal("operator approval failed")}
 completed,err:=goClient.Execution(ctx,goResult.ReceiptID);if err!=nil||!completed.Confirmed()||h.calls.Load()!=1{t.Fatal("shared completion failed")}
 for _,lang:=range []string{"python","typescript"}{result:=f16External(t,lang,srv.URL,token,"status",goResult.ReceiptID);if !result.Confirmed()||result.ReceiptID!=completed.ReceiptID{t.Fatal("SDK status divergence")}}
}
func TestF16T03T04OtherSDKUnknownAndUncertainNoRetry(t *testing.T){
 if os.Getenv("PUL_F16_SDK_TEST")!="true"{t.Skip("cross-language SDKs built in dedicated F16 workflow")}
 token:=model.GenerateToken();var writes atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+token||r.Header.Get("X-PUL-App")!="a"||r.Header.Get("X-PUL-Admin-Token")!=""{t.Error("incorrect credential boundary")}
  if r.Method=="POST"{writes.Add(1);w.WriteHeader(503);w.Write([]byte(`{"status":"uncertain","receiptId":"rec_1","providerEffect":"attempted_unknown"}`));return}
  w.Write([]byte(`{"status":"future_state","receiptId":"rec_1"}`))
 }));defer srv.Close()
 for i,lang:=range []string{"python","typescript"}{if r:=f16External(t,lang,srv.URL,token,"uncertain");r.Status!="uncertain"||writes.Load()!=int32(i+1){t.Fatal("unsafe retry")};if r:=f16External(t,lang,srv.URL,token,"unknown");r.Status!="unknown"||r.RawStatus!="future_state"{t.Fatal("forward compatibility failed")}}
}
