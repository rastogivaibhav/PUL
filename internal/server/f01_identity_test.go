package server
import (
 "bytes"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "sync"
 "testing"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/connector"
)

func TestF01IdentityAndAdministration(t *testing.T) {
 s:=newTestServer(t)
 s.reg=connector.NewRegistry(&baselineConnector{})
 t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS","")
 token:=model.GenerateToken()
 for _,a:=range []model.App{{ID:"a",Status:"active",TokenHash:model.HashToken(token),AllowedOperations:[]string{"test.baseline.read"}},{ID:"b",Status:"active",TokenHash:model.HashToken("other")}} {
  if err:=s.st.UpsertApp(a);err!=nil{t.Fatal(err)}
 }
 if err:=s.st.SaveReceipt(model.Receipt{ID:"other-receipt",App:"b"});err!=nil{t.Fatal(err)}
 h:=s.Handler()
 call:=func(method,path,body,appToken,admin string)*httptest.ResponseRecorder{
  req:=httptest.NewRequest(method,path,strings.NewReader(body))
  if appToken!=""{req.Header.Set("Authorization","Bearer "+appToken)}
  if admin!=""{req.Header.Set("X-PUL-Admin-Token",admin)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w
 }
 assert:=func(w *httptest.ResponseRecorder,code int){t.Helper();if w.Code!=code{t.Fatalf("got %d want %d: %s",w.Code,code,w.Body.String())}}
 // T01 and T02
 assert(call("GET","/v1/apps?token=admin-secret","","",""),401)
 for _,p:=range []string{"/v1/apps","/v1/apps/a/allow/test.baseline.read","/v1/apps/a/rotate","/v1/apps/a/revoke","/v1/approvals/missing/approve"}{
  assert(call("POST",p,"{}",token,""),401)
 }
 assert(call("GET","/v1/receipts?app=b","",token,""),401)
 assert(call("GET","/v1/apps","",token,"admin-secret"),401)
 assert(call("GET","/v1/receipts/missing","","",""),401)
 assert(call("POST","/mcp/call",`{"tool":"test_baseline_read","caller":{"app":"b"},"input":{}}`,token,""),401)
 // T03: app binding verified; agent/user claims are discarded, not authenticated.
 body:=`{"operation":"test.baseline.read","caller":{"app":"a","agent":"forged","user":"forged"},"input":{"query":"fixture"}}`
 assert(call("POST","/v1/execute",strings.Replace(body,`"app":"a"`,`"app":"b"`,1),token,""),401)
 assert(call("POST","/v1/execute",body,"","admin-secret"),401)
 w:=call("POST","/v1/execute",body,token,"");assert(w,200)
 var result model.ExecutionResult
 if err:=json.Unmarshal(w.Body.Bytes(),&result);err!=nil{t.Fatal(err)}
 rec,ok:=s.st.GetReceipt(result.ReceiptID);if !ok||rec.App!="a"||rec.Agent!=""||rec.User!=""{t.Fatal("unverified identity persisted")}
 w=call("POST","/mcp/call",`{"tool":"test_baseline_read","caller":{"app":"a","agent":"forged","user":"forged"},"input":{}}`,token,"");assert(w,200)
 if err:=json.Unmarshal(w.Body.Bytes(),&result);err!=nil{t.Fatal(err)}
 rec,ok=s.st.GetReceipt(result.ReceiptID);if !ok||rec.Agent!=""||rec.User!=""{t.Fatal("bridge persisted unverified identity")}
 // T04: concurrent rotations serialize; exactly one returned token remains valid.
 var wg sync.WaitGroup
 tokens:=make(chan string,2)
 for i:=0;i<2;i++{wg.Add(1);go func(){defer wg.Done();w:=call("POST","/v1/apps/a/rotate","{}","","admin-secret");if w.Code!=200{t.Errorf("rotation %d",w.Code);return};var a model.AppRegistrationResponse;if json.Unmarshal(w.Body.Bytes(),&a)!=nil||a.Token==""{t.Error("missing token");return};tokens<-a.Token}()}
 wg.Wait();close(tokens)
 assert(call("POST","/v1/execute",body,token,""),401)
 valid:=0;var newest string
 for tok:=range tokens {if call("POST","/v1/execute",body,tok,"").Code==200{valid++;newest=tok}}
 if valid!=1{t.Fatalf("valid rotations=%d",valid)}
 assert(call("POST","/v1/apps/a/revoke","{}","","admin-secret"),200)
 assert(call("POST","/v1/execute",body,newest,""),401)
 t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS","true")
 assert(call("POST","/v1/execute",body,"",""),401)
}

func TestF01RequestBounds(t *testing.T){
 s:=newTestServer(t);h:=s.Handler()
 req:=httptest.NewRequest(http.MethodPost,"/v1/execute",bytes.NewReader(bytes.Repeat([]byte("x"),maxRequestBody+1)))
 req.ContentLength=-1
 w:=httptest.NewRecorder();h.ServeHTTP(w,req)
 if w.Code!=413{t.Fatalf("oversize got %d",w.Code)}
 limited:=false
 for i:=0;i<requestsPerSecond+1;i++{w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/v1/apps",nil));if w.Code==429{limited=true;break}}
 if !limited{t.Fatal("admission limit not enforced")}
}
