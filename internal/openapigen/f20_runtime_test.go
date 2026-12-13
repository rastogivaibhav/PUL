package openapigen

import(
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/json"
 "net"
 "net/http"
 "net/http/httptest"
 "net/url"
 "path/filepath"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "github.com/modelcontextprotocol/go-sdk/mcp"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/fixtures"
 "github.com/vaibhav/pul/internal/mcpadapter"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
 "github.com/vaibhav/pul/internal/server"
 "github.com/vaibhav/pul/internal/signedevidence"
 "github.com/vaibhav/pul/internal/sqlstore"
)
func TestF20ControlledAPIThroughNativeMCP(t *testing.T){
 t.Setenv("PUL_ADMIN_TOKEN","fixture-operator");t.Setenv("PUL_SECRET_KEY","");t.Setenv("PUL_ALLOW_LEGACY_GLOBAL_CREDENTIALS","");t.Setenv("PUL_REQUIRE_LIVE","")
 ctx,cancel:=context.WithTimeout(context.Background(),40*time.Second);defer cancel()
 raw:=[]byte(fixture);m,e:=Generate(raw,"fixture");if e!=nil{t.Fatal(e)}
 p,e:=Review(raw,"fixture",ReviewDigest(m));if e!=nil{t.Fatal(e)}
 var calls atomic.Int32
 provider:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls.Add(1)
  if r.Host!="api.example.com"||r.Method!="GET"||r.URL.Path!="/v1/items/example"||r.URL.Query().Get("limit")!="2"||r.Header.Get("Authorization")!="Bearer fixture-provider-secret"{t.Error("fixture provider received wrong bound request");w.WriteHeader(400);return}
  w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"fixture":true}`))
 }));defer provider.Close()
 // Test-only transport: route the fixed public-shaped destination to a local
 // TLS fixture. Production uses outbound.Client and cannot select this path.
 client:=*provider.Client();transport:=client.Transport.(*http.Transport).Clone();u,_:=url.Parse(provider.URL);transport.TLSClientConfig.ServerName=u.Hostname()
 transport.DialContext=func(ctx context.Context,network,addr string)(net.Conn,error){if addr!="api.example.com:443"{t.Error("unexpected destination");return nil,context.Canceled};return (&net.Dialer{}).DialContext(ctx,network,provider.Listener.Addr().String())}
 client.Transport=transport;client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse};p.client=&client
 dir:=t.TempDir();st,e:=sqlstore.Open(ctx,"sqlite",filepath.Join(dir,"state.sqlite"));if e!=nil{t.Fatal(e)};defer st.Close()
 vault,e:=secret.NewEncryptedFileStore(filepath.Join(dir,"vault.json"));if e!=nil{t.Fatal(e)}
 broker:=connections.New(vault,nil);if e=broker.RegisterReviewedProvider(p.Provider(),p.Digest(),func(token string)connections.ScopedConnector{return p.Scoped(token)});e!=nil{t.Fatal(e)}
 token,foreign:=model.GenerateToken(),model.GenerateToken()
 op:="api.fixture.getitem"
 a:=model.App{ID:"a",Status:"active",Environment:"local",TokenHash:model.HashToken(token),PolicyRules:[]model.PolicyRule{{Effect:"allow",Operation:op,Connection:"fixture:work",Resources:map[string]string{"path.id":"example"}}}}
 b:=model.App{ID:"b",Status:"active",Environment:"local",TokenHash:model.HashToken(foreign),AllowedOperations:[]string{op}}
 for _,app:=range []model.App{a,b}{if e=st.UpsertApp(app);e!=nil{t.Fatal(e)}}
 s:=server.NewWithConnections(st,connector.NewRegistry(p),broker)
 pub,priv,_:=ed25519.GenerateKey(rand.Reader);signer,_:=signedevidence.NewSigner(priv);s.EnableEvidenceSigner(signer)
 rows,e:=SyntheticFixtures(p,"a","synthetic");if e!=nil{t.Fatal(e)};encoded,_:=json.Marshal(rows);cat,e:=fixtures.Parse(encoded,p.Operations());if e!=nil{t.Fatal(e)};s.EnableFixtures(cat)
 handler:=s.Handler()
 request:=func(method,path,body,role string)*httptest.ResponseRecorder{
  req:=httptest.NewRequest(method,path,strings.NewReader(body))
  switch role{case "admin":req.Header.Set("X-PUL-Admin-Token","fixture-operator");case "a":req.Header.Set("Authorization","Bearer "+token);req.Header.Set("X-PUL-App","a");case "b":req.Header.Set("Authorization","Bearer "+foreign);req.Header.Set("X-PUL-App","b")}
  w:=httptest.NewRecorder();handler.ServeHTTP(w,req);return w
 }
 connBody:=`{"id":"fixture:work","appId":"a","environment":"local","operations":["api.fixture.getitem"],"token":"fixture-provider-secret"}`
 if w:=request("POST","/v1/connections",connBody,"a");w.Code!=401{t.Fatal("app created connection")}
 if w:=request("POST","/v1/connections",connBody,"admin");w.Code!=201||strings.Contains(w.Body.String(),"fixture-provider-secret"){t.Fatal("operator connection creation failed")}
 backend:=httptest.NewServer(handler);defer backend.Close()
 tlsServer:=httptest.NewUnstartedServer(nil)
 gateway,e:=mcpadapter.NewRemoteHandler(backend.URL,tlsServer.Listener.Addr().String(),mcpadapter.RemoteLimits{});if e!=nil{t.Fatal(e)}
 tlsServer.Config.Handler=gateway;tlsServer.StartTLS();defer tlsServer.Close()
 name,_:=mcpadapter.ToolName(op)
 for _,version:=range []string{"2025-11-25","2026-07-28"}{
  before:=calls.Load()
  c:=*tlsServer.Client();base:=c.Transport;c.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){r=r.Clone(r.Context());r.Header.Set("Authorization","Bearer "+token);return base.RoundTrip(r)})
  tr:=&mcp.StreamableClientTransport{Endpoint:tlsServer.URL+"/mcp/a",HTTPClient:&c,MaxRetries:-1,DisableStandaloneSSE:true}
  sdk:=mcp.NewClient(&mcp.Implementation{Name:"pul-generated-fixture",Version:"1"},nil)
  session,e:=sdk.Connect(ctx,tr,&mcp.ClientSessionOptions{ProtocolVersion:version});if e!=nil{t.Fatal("native MCP connect failed",e)}
  if session.InitializeResult().ProtocolVersion!=version{t.Fatal("protocol fallback")}
  list,e:=session.ListTools(ctx,nil);if e!=nil{t.Fatal(e)};found:=false;for _,tool:=range list.Tools{if tool.Name==name{found=true}};if !found{t.Fatal("reviewed tool not discovered")}
  r,e:=session.CallTool(ctx,&mcp.CallToolParams{Name:name,Arguments:map[string]any{"connection":"fixture:work","idempotencyKey":"fixture-"+version,"input":map[string]any{"path":map[string]any{"id":"example"},"query":map[string]any{"limit":2}}}})
  if e!=nil||r==nil||r.IsError{t.Fatal("native MCP call failed")}
  var pending mcpadapter.Result;encoded,_:=json.Marshal(r.StructuredContent);if json.Unmarshal(encoded,&pending)!=nil||pending.Status!="approval_required"||calls.Load()!=before{t.Fatal("MCP bypassed approval")}
  if w:=request("POST","/v1/approvals/"+pending.ApprovalID+"/approve","{}","a");w.Code!=401{t.Fatal("self approval")}
  if w:=request("POST","/v1/approvals/"+pending.ApprovalID+"/approve","{}","admin");w.Code!=200||calls.Load()!=before+1{t.Fatal("approved fixture execution failed",w.Code)}
  w:=request("GET","/v1/evidence/attestation/"+pending.ReceiptID,"","a")
  if w.Code!=200||signedevidence.Verify(w.Body.Bytes(),map[string]ed25519.PublicKey{signedevidence.KeyID(pub):pub})!=nil||strings.Contains(w.Body.String(),"fixture-provider-secret"){t.Fatal("signed fixture receipt invalid")}
  if w:=request("GET","/v1/evidence/attestation/"+pending.ReceiptID,"","b");w.Code!=404{t.Fatal("foreign evidence")}
  session.Close()
 }
 // Synthetic mock with the generated shape stays offline, uses F13, and
 // cannot count as a live provider effect.
 mock:=`{"operation":"api.fixture.getitem","caller":{"app":"a"},"connection":"fixture:work","mode":"mock","fixtureNamespace":"synthetic","input":{"path":{"id":"example"}}}`
 if w:=request("POST","/v1/execute",mock,"a");w.Code!=200||!strings.Contains(w.Body.String(),"none_simulated")||calls.Load()!=2{t.Fatal("synthetic fixture did not remain offline")}
 foreignReq:=`{"operation":"api.fixture.getitem","caller":{"app":"b"},"connection":"fixture:work","input":{"path":{"id":"example"}}}`
 if w:=request("POST","/v1/execute",foreignReq,"b");w.Code!=403||calls.Load()!=2{t.Fatal("foreign connection dispatched")}
 if w:=request("POST","/v1/connections/fixture:work/revoke","","admin");w.Code!=200{t.Fatal("revoke failed")}
 live:=`{"operation":"api.fixture.getitem","caller":{"app":"a"},"connection":"fixture:work","input":{"path":{"id":"example"}}}`
 if w:=request("POST","/v1/execute",live,"a");w.Code!=403||calls.Load()!=2{t.Fatal("revoked connection dispatched")}
}
