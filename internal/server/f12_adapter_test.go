package server

import (
 "context"
 "encoding/json"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/vaibhav/pul/internal/mcpadapter"
 "github.com/vaibhav/pul/internal/model"
)

func TestF12AdapterScopedExecutionAndReceipts(t *testing.T){
 h:=f05Setup(t,true);app,_:=h.st.GetApp("a");token:=model.GenerateToken();app.TokenHash=model.HashToken(token)
 app.PolicyRules=[]model.PolicyRule{
  {Effect:"allow",Operation:"repo.github.search_code",Connection:"github:work"},
  {Effect:"approval",Operation:"repo.github.create_issue",Connection:"github:work",Resources:map[string]string{"repository":"example/checkout"}},
 };if err:=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 ctx:=context.Background();srv:=httptest.NewServer(h.s.Handler());defer srv.Close()
 a,err:=mcpadapter.New(srv.URL,"a",token);if err!=nil{t.Fatal(err)}
 tools,err:=a.List(ctx);if err!=nil||len(tools)!=2{t.Fatal("unexpected scoped tool inventory")}
 read,_:=mcpadapter.ToolName("repo.github.search_code");write,_:=mcpadapter.ToolName("repo.github.create_issue")
 bad,_:=mcpadapter.ToolName("chat.slack.post_message")
 if res:=a.Call(ctx,bad,json.RawMessage(`{"input":{"channel":"C123","text":"test"},"connection":"slack:work","idempotencyKey":"x"}`));!res.IsError||h.calls.Load()!=0{t.Fatal("ungranted tool dispatched")}
 for _,raw:=range []string{
  `{"input":{"query":"fixture"},"connection":"github:work","caller":{"app":"b"}}`,
  `{"input":{"query":"fixture","query":"other"},"connection":"github:work"}`,
  `{"input":{},"connection":"github:work"}`,
  `{"input":{"query":"fixture"},"connection":"slack:work"}`,
 }{if res:=a.Call(ctx,read,json.RawMessage(raw));!res.IsError||h.calls.Load()!=0{t.Fatal("invalid arguments dispatched")}}
 readResult:=a.Call(ctx,read,json.RawMessage(`{"input":{"query":"fixture"},"connection":"github:work","idempotencyKey":"read-1"}`))
 if readResult.IsError||readResult.Status!="completed"||readResult.ProviderEffect!="confirmed_success"||h.calls.Load()!=1{t.Fatal("scoped read did not use runtime")}
 denied:=a.Call(ctx,write,json.RawMessage(`{"input":{"owner":"example","repo":"forbidden","title":"fixture"},"connection":"github:work","idempotencyKey":"deny-1"}`))
 if !denied.IsError||denied.Status!="denied"||denied.ReceiptID==""||denied.ProviderEffect!="not_attempted"||h.calls.Load()!=1{t.Fatal("resource deny bypassed or denial evidence lost")}
 pending:=a.Call(ctx,write,json.RawMessage(`{"input":{"owner":"example","repo":"checkout","title":"fixture"},"connection":"github:work","idempotencyKey":"write-1"}`))
 if pending.IsError||pending.Status!="approval_required"||pending.ProviderEffect!="not_attempted"||pending.ApprovalID==""||h.calls.Load()!=1{t.Fatal("pending write dispatched or lost evidence")}
 observed,err:=a.Receipt(ctx,pending.ReceiptID);if err!=nil||observed.Status!="approval_required"{t.Fatal("receipt lookup failed")}
 foreign:=model.GenerateToken();if err=h.st.UpsertApp(model.App{ID:"b",Status:"active",Environment:"local",TokenHash:model.HashToken(foreign)});err!=nil{t.Fatal(err)}
 b,err:=mcpadapter.New(srv.URL,"b",foreign);if err!=nil{t.Fatal(err)}
 if _,err=b.Receipt(ctx,pending.ReceiptID);err==nil{t.Fatal("foreign receipt visible")}
 if _,err=a.Receipt(ctx,"../apps");err==nil{t.Fatal("invalid receipt ID accepted")}
 // A previously listed tool cannot be used after the operator removes grant.
 app.PolicyRules=[]model.PolicyRule{};app.PolicyRevision++
 if err=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 if res:=a.Call(ctx,read,json.RawMessage(`{"input":{"query":"fixture"},"connection":"github:work"}`));!res.IsError||h.calls.Load()!=1{t.Fatal("stale tool grant dispatched")}
 // Authentication is checked again for every list, call and receipt.
 app.Status="revoked";if err=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 if _,err=a.List(ctx);err==nil{t.Fatal("revoked app listed tools")}
 if _,err=a.Receipt(ctx,pending.ReceiptID);err==nil{t.Fatal("revoked app read evidence")}
}

func TestF12BaselineLegacyBridgeIsNotNativeMCP(t *testing.T){
 h:=f05Setup(t,false)
 req:=httptest.NewRequest("GET","/mcp/tools",nil);req.Header.Set("Authorization","Bearer fixture-app");req.Header.Set("X-PUL-App","a")
 w:=httptest.NewRecorder();h.s.Handler().ServeHTTP(w,req)
 if w.Code!=200||!strings.Contains(w.Body.String(),"repo_github_search_code"){t.Fatal("legacy HTTP characterization changed")}
 req=httptest.NewRequest("POST","/mcp",strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
 w=httptest.NewRecorder();h.s.Handler().ServeHTTP(w,req)
 if w.Code!=404{t.Fatal("unexpected native MCP route")}
}
