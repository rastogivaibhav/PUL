package server

import(
 "context"
 "net/http"
 "net/http/httptest"
 "testing"
 "time"
 "sync"
 "github.com/modelcontextprotocol/go-sdk/mcp"
 "github.com/vaibhav/pul/internal/mcpadapter"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/model"
)
type f18BearerTransport struct{base http.RoundTripper;token string}
func(t f18BearerTransport)RoundTrip(r *http.Request)(*http.Response,error){
 cloned:=r.Clone(r.Context());cloned.Header.Set("Authorization","Bearer "+t.token)
 return t.base.RoundTrip(cloned)
}
func TestF18TLSNativeSDKSharedRuntime(t *testing.T){
 for _,version:=range []string{"2025-11-25","2026-07-28"}{t.Run(version,func(t *testing.T){f18TLSSharedRuntime(t,version)})}
}
func f18TLSSharedRuntime(t *testing.T,version string){
 h:=f05Setup(t,true);ctx,cancel:=context.WithTimeout(context.Background(),40*time.Second);defer cancel()
 a,_:=h.st.GetApp("a");ta,tb:=model.GenerateToken(),model.GenerateToken();a.TokenHash=model.HashToken(ta)
 a.PolicyRules=[]model.PolicyRule{{Effect:"allow",Operation:"repo.github.search_code",Connection:"github:work"},{Effect:"approval",Operation:"repo.github.create_issue",Connection:"github:work",Resources:map[string]string{"repository":"example/checkout"}}}
 if err:=h.st.UpsertApp(a);err!=nil{t.Fatal(err)}
 b:=model.App{ID:"b",Environment:"local",Status:"active",TokenHash:model.HashToken(tb),AllowedOperations:[]string{"repo.github.search_code"}}
 if err:=h.st.UpsertApp(b);err!=nil{t.Fatal(err)}
 if _,err:=h.broker.Create(ctx,connections.Connection{ID:"github:other",Provider:"github",AppID:"b",Environment:"local",Operations:[]string{"repo.github.search_code"}},"fixture-other");err!=nil{t.Fatal(err)}
 backend:=httptest.NewServer(h.s.Handler());defer backend.Close()
 tlsServer:=httptest.NewUnstartedServer(nil)
 gateway,err:=mcpadapter.NewRemoteHandler(backend.URL,tlsServer.Listener.Addr().String(),mcpadapter.RemoteLimits{});if err!=nil{t.Fatal(err)}
 tlsServer.Config.Handler=gateway;tlsServer.StartTLS();defer tlsServer.Close()
 connect:=func(app,token string)*mcp.ClientSession{
  client:=*tlsServer.Client();client.Transport=f18BearerTransport{client.Transport,token};client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
  tr:=&mcp.StreamableClientTransport{Endpoint:tlsServer.URL+"/mcp/"+app,HTTPClient:&client,MaxRetries:-1,DisableStandaloneSSE:true}
  c:=mcp.NewClient(&mcp.Implementation{Name:"pul-remote-fixture",Version:"1"},nil)
  session,e:=c.Connect(ctx,tr,&mcp.ClientSessionOptions{ProtocolVersion:version});if e!=nil{t.Fatal("SDK TLS initialization failed: ",e)}
  if session.InitializeResult().ProtocolVersion!=version{t.Fatal("wrong remote protocol")};return session
 }
 sa,sb:=connect("a",ta),connect("b",tb);defer sa.Close();defer sb.Close()
 var wg sync.WaitGroup
 for _,session:=range []*mcp.ClientSession{sa,sb}{wg.Add(1);go func(s *mcp.ClientSession){defer wg.Done();if list,e:=s.ListTools(ctx,nil);e!=nil||len(list.Tools)<3{t.Error("concurrent list failed")}}(session)};wg.Wait()
 read,_:=mcpadapter.ToolName("repo.github.search_code");write,_:=mcpadapter.ToolName("repo.github.create_issue")
 call:=func(s *mcp.ClientSession,name string,args any)(*mcp.CallToolResult,error){return s.CallTool(ctx,&mcp.CallToolParams{Name:name,Arguments:args})}
 r,e:=call(sa,read,map[string]any{"connection":"github:work","input":map[string]any{"query":"fixture"},"idempotencyKey":"f18-a"})
 result:=f12Result(t,r,e);if r.IsError||result["status"]!="completed"||h.calls.Load()!=1{t.Fatal("remote read failed")}
 receipt:=result["receiptId"].(string)
 r,e=call(sb,"pul_receipt",map[string]any{"receiptId":receipt});result=f12Result(t,r,e);if !r.IsError||result["receiptId"]!=nil{t.Fatal("foreign receipt disclosed")}
 r,e=call(sb,read,map[string]any{"connection":"github:work","input":map[string]any{"query":"fixture"},"idempotencyKey":"f18-foreign"})
 result=f12Result(t,r,e);if !r.IsError||h.calls.Load()!=1{t.Fatal("foreign connection dispatched")}
 r,e=call(sb,read,map[string]any{"connection":"github:other","input":map[string]any{"query":"fixture"},"idempotencyKey":"f18-b"})
 result=f12Result(t,r,e);if r.IsError||result["status"]!="completed"||h.calls.Load()!=2{t.Fatal("second app read failed")}
 r,e=call(sa,write,map[string]any{"connection":"github:work","input":map[string]any{"owner":"example","repo":"checkout","title":"fixture"},"idempotencyKey":"f18-approval"})
 result=f12Result(t,r,e);if r.IsError||result["status"]!="approval_required"||result["providerEffect"]!="not_attempted"||h.calls.Load()!=2{t.Fatal("approval bypassed")}
 // A client that supplies a forged caller must be rejected before dispatch.
 r,e=call(sa,read,map[string]any{"connection":"github:work","input":map[string]any{"query":"fixture"},"caller":map[string]any{"app":"b"}})
 result=f12Result(t,r,e);if !r.IsError||h.calls.Load()!=2{t.Fatal("caller impersonation")}
 a.PolicyRules=[]model.PolicyRule{};a.PolicyRevision++;if err=h.st.UpsertApp(a);err!=nil{t.Fatal(err)}
 if _,e=call(sa,read,map[string]any{"connection":"github:work","input":map[string]any{"query":"fixture"}});e==nil||h.calls.Load()!=2{t.Fatal("revoked grant invoked")}
 b.Status="revoked";if err=h.st.UpsertApp(b);err!=nil{t.Fatal(err)}
 if _,e=sb.ListTools(ctx,nil);e==nil{t.Fatal("revoked app session still active")}
}
