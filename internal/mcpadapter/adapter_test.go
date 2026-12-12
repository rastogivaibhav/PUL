package mcpadapter

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "sync/atomic"
 "testing"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
)

func TestF12AdapterNamesAndCredentialBoundary(t *testing.T){
 seen:=map[string]bool{}
 for _,op:=range []string{"repo.github.search_code","repo.github.search.code","repo_github.search_code","repo.github.search-code","repo.github.search_u_code"}{
  name,err:=ToolName(op);if err!=nil||seen[name]{t.Fatal("tool name collision")};seen[name]=true
 }
 token:=model.GenerateToken()
 for _,endpoint:=range []string{"https://127.0.0.1:8080","http://example.com:8080","http://127.0.0.1:8080/path","http://127.0.0.1:8080?secret=x","http://127.0.0.1:8080?","http://user@127.0.0.1:8080","http://127.0.0.1:0"}{
  if _,err:=New(endpoint,"a",token);err==nil{t.Fatal("unsafe endpoint accepted")}
 }
 if _,err:=New("http://127.0.0.1:8080","a","");err==nil{t.Fatal("missing app token accepted")}
 if _,err:=New("http://127.0.0.1:8080","a","fixture-operator");err==nil{t.Fatal("invalid app token accepted")}
}
func TestF12AdapterRedactedOutcomeAndNoRedirect(t *testing.T){
 token:=model.GenerateToken()
 t.Setenv("PUL_ADMIN_TOKEN","fixture-private-operator")
 t.Setenv("PUL_CONNECTOR_GITHUB_TOKEN","fixture-private-provider")
 op:=connector.Describe(model.Operation{Name:"repo.github.search_code",Provider:"github",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone})
 var dispatch,redirect atomic.Int32
 other:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){redirect.Add(1)}));defer other.Close()
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+token||r.Header.Get("X-PUL-App")!="a"||r.Header.Get("X-PUL-Admin-Token")!=""{t.Error("credential boundary violated")}
  switch r.URL.Path{
  case "/v1/operations":json.NewEncoder(w).Encode([]model.Operation{op})
  case "/v1/execute":
   switch dispatch.Add(1){case 2:http.Redirect(w,r,other.URL,http.StatusTemporaryRedirect);return;case 3:w.WriteHeader(503);w.Write([]byte(`{"error":"fixture-private-provider"}`));return}
   json.NewEncoder(w).Encode(model.ExecutionResult{Status:model.ExecCompleted,Mode:"live",ReceiptID:"rec_123",ProviderEffect:"confirmed_success",Output:map[string]any{"token":"fixture-private-provider","nested":map[string]any{"operator":"fixture-private-operator"}},Error:token})
  default:t.Error("unexpected request path")
  }
 }));defer srv.Close()
 a,err:=New(srv.URL,"a",token);if err!=nil{t.Fatal(err)}
 name,_:=ToolName(op.Name)
 args:=json.RawMessage(`{"input":{"query":"fixture"},"connection":"github:work"}`)
 result:=a.Call(context.Background(),name,args)
 raw,_:=json.Marshal(result);if result.IsError||result.ReceiptID!="rec_123"{t.Fatal("valid outcome lost")}
 for _,secret:=range []string{token,"fixture-private-provider","fixture-private-operator"}{if strings.Contains(string(raw),secret){t.Fatal("secret copied to tool result")}}
 if result=a.Call(context.Background(),name,args);!result.IsError||redirect.Load()!=0{t.Fatal("redirect followed or classified as success")}
 if result=a.Call(context.Background(),name,args);!result.IsError||result.Status!="uncertain"||result.ProviderEffect!="attempted_unknown"{t.Fatal("missing runtime outcome was classified as known failure")}
 if dispatch.Load()!=3{t.Fatal("unexpected automatic retry")}
}
func TestF12AdapterMalformedArguments(t *testing.T){
 for _,raw:=range []string{`null`,`[]`,`{"input":{}} {}`,`{"input":{"x":1,"x":2}}`,`{"input":{},"input":{}}`,strings.Repeat("[",40)+"0"+strings.Repeat("]",40)}{
  if _,err:=strictObject([]byte(raw));err==nil{t.Fatal("ambiguous or malformed argument accepted")}
 }
}
