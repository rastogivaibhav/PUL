package federation_test

import (
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "fmt"
 "sort"
 "github.com/modelcontextprotocol/go-sdk/mcp"
 "github.com/vaibhav/pul/internal/mcpadapter"
 "encoding/base64"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/federation"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
 "github.com/vaibhav/pul/internal/server"
 "github.com/vaibhav/pul/internal/signedevidence"
 "github.com/vaibhav/pul/internal/sqlstore"
)

type tlsProvider struct{client *http.Client;endpoint,token string; forbidden bool}
func(c *tlsProvider)Provider()string{return "github"}
func(c *tlsProvider)Health(context.Context)error{return nil}
func(c *tlsProvider)VerifyIdentity(context.Context)(string,[]string,error){return "controlled-fixture-account",nil,nil}
func(c *tlsProvider)Operations()[]model.Operation{return []model.Operation{
 {Name:"repo.github.create_issue",Provider:"github",Risk:model.RiskWrite,ApprovalDefault:model.ApprovalRequired},
 {Name:"repo.github.search_code",Provider:"github",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone},
}}
func(c *tlsProvider)Execute(ctx context.Context,req model.ExecutionRequest)(map[string]any,error){
 if c.forbidden||c.client==nil{return nil,errors.New("source provider must never execute")}
 raw,e:=json.Marshal(req.Input);if e!=nil{return nil,e}
 r,e:=http.NewRequestWithContext(ctx,"POST",c.endpoint+"/"+req.Operation,strings.NewReader(string(raw)));if e!=nil{return nil,e}
 r.Header.Set("Authorization","Bearer "+c.token);r.Header.Set("Content-Type","application/json")
 res,e:=c.client.Do(r);if e!=nil{return nil,e};defer res.Body.Close()
 if res.StatusCode!=200{return nil,errors.New("provider rejected")}
 return map[string]any{"fixture":true},nil
}
type localRT func(*http.Request)(*http.Response,error)
func(f localRT)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}

func TestF21TLSGovernedRuntimesAndReconciliation(t *testing.T){
 t.Setenv("PUL_ADMIN_TOKEN","fixture-operator");t.Setenv("PUL_SECRET_KEY","");t.Setenv("PUL_ALLOW_LEGACY_GLOBAL_CREDENTIALS","");t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS","")
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 var providerCalls atomic.Int32
 provider:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer fixture-destination-provider"||r.TLS==nil{t.Error("destination credential or TLS absent");w.WriteHeader(401);return}
  raw,e:=io.ReadAll(io.LimitReader(r.Body,4096));if e!=nil||!json.Valid(raw){t.Error("invalid fixture input");w.WriteHeader(400);return}
  providerCalls.Add(1);_,_=w.Write([]byte(`{"fixture":true}`))
 }));defer provider.Close()
 now:=time.Now()
 apub,akey,_:=ed25519.GenerateKey(rand.Reader);bpub,bkey,_:=ed25519.GenerateKey(rand.Reader)
 _,asign,_:=ed25519.GenerateKey(rand.Reader);_,bsign,_:=ed25519.GenerateKey(rand.Reader)
 as,_:=signedevidence.NewSigner(asign);bs,_:=signedevidence.NewSigner(bsign)
 ar:=connector.NewRegistry(&tlsProvider{forbidden:true});br:=connector.NewRegistry(&tlsProvider{client:provider.Client(),endpoint:provider.URL})
 ops:=ar.Operations();if model.Digest(ops)!=model.Digest(br.Operations()){t.Fatal("fixture contract mismatch")}
 aid,bid:=federation.Identity(apub),federation.Identity(bpub)
 names:=[]string{"repo.github.create_issue","repo.github.search_code"}
 pa:=federation.Peer{ID:aid,PublicKey:base64.RawStdEncoding.EncodeToString(apub),Endpoint:"https://source.example.com",Expires:now.Add(time.Hour).Unix(),Exports:names}
 pb:=federation.Peer{ID:bid,PublicKey:base64.RawStdEncoding.EncodeToString(bpub),Endpoint:"https://receiver.example.com",Expires:now.Add(time.Hour).Unix()}
 left,e:=federation.New(akey,[]federation.Peer{pb},ops);if e!=nil{t.Fatal(e)}
 right,e:=federation.New(bkey,[]federation.Peer{pa},ops);if e!=nil{t.Fatal(e)}
 adir,bdir:=t.TempDir(),t.TempDir()
 adb,e:=sqlstore.Open(ctx,"sqlite",filepath.Join(adir,"state.sqlite"));if e!=nil{t.Fatal(e)};defer adb.Close()
 bdb,e:=sqlstore.Open(ctx,"sqlite",filepath.Join(bdir,"state.sqlite"));if e!=nil{t.Fatal(e)};defer bdb.Close()
 av,e:=secret.NewEncryptedFileStore(filepath.Join(adir,"vault.json"));if e!=nil{t.Fatal(e)}
 bv,e:=secret.NewEncryptedFileStore(filepath.Join(bdir,"vault.json"));if e!=nil{t.Fatal(e)}
 am:=connections.New(av,func(token string)connections.ScopedConnector{return &tlsProvider{forbidden:true,token:token}})
 bm:=connections.New(bv,func(token string)connections.ScopedConnector{return &tlsProvider{client:provider.Client(),endpoint:provider.URL,token:token}})
 token:=model.GenerateToken()
 a:=model.App{ID:"source",Environment:"local",Status:"active",TokenHash:model.HashToken(token),AllowedOperations:names}
 foreign:=model.App{ID:"other",Environment:"local",Status:"active",TokenHash:model.HashToken("fixture-other-app"),AllowedOperations:names}
 b:=model.App{ID:"f21-peer-source",Environment:"local",Status:"active",AllowedOperations:names}
 for _,app:=range []model.App{a,foreign}{if e=adb.UpsertApp(app);e!=nil{t.Fatal(e)}}
 if e=bdb.UpsertApp(b);e!=nil{t.Fatal(e)}
 conn:="github:receiver-fixture"
 if _,e=bm.Create(ctx,connections.Connection{ID:conn,Provider:"github",AppID:b.ID,Environment:"local",Operations:names},"fixture-destination-provider");e!=nil{t.Fatal(e)}
 inbound:=[]federation.DelegationRoute{};outbound:=[]federation.OutboundRoute{}
 aliases:=map[string]string{}
 for i,op:=range ops{
  route:=federation.DelegationRoute{Peer:aid,SourceApp:a.ID,DestinationApp:b.ID,Operation:op.Name,Contract:model.Digest(op),Connection:conn,Environment:"local"}
  alias:="github:f21-route-"+string(rune('a'+i));aliases[op.Name]=alias
  inbound=append(inbound,route);outbound=append(outbound,federation.OutboundRoute{To:bid,Route:route,LocalConnection:alias,LocalEnvironment:"local"})
 }
 if e=left.UseRevocations(av);e!=nil{t.Fatal(e)};if e=right.UseRevocations(bv);e!=nil{t.Fatal(e)}
 if e=left.InstallRoutes(av,nil,now);e!=nil{t.Fatal(e)};if e=left.InstallOutboundRoutes(av,outbound,ops,now);e!=nil{t.Fatal(e)}
 if e=right.InstallRoutes(bv,inbound,now);e!=nil{t.Fatal(e)};if e=right.InstallOutboundRoutes(bv,nil,ops,now);e!=nil{t.Fatal(e)}
 source:=server.NewWithConnections(adb,ar,am);source.EnableEvidenceSigner(as);source.EnableFederation(left)
 dest:=server.NewWithConnections(bdb,br,bm);dest.EnableEvidenceSigner(bs);dest.EnableFederation(right)
 if _,e=source.EnableFederationExecution("source.example.com");e!=nil{t.Fatal(e)}
 handler,e:=dest.EnableFederationExecution("receiver.example.com");if e!=nil{t.Fatal(e)}
 remote:=httptest.NewTLSServer(handler);defer remote.Close()
 var sends atomic.Int32;var drop atomic.Bool
 installClient:=func(){federation.SetF21TestClient(left,func(host string)*http.Client{
  if host!="receiver.example.com"{t.Error("unexpected federation origin")}
  c:=*remote.Client();base:=c.Transport;c.Transport=localRT(func(r *http.Request)(*http.Response,error){
   clone:=r.Clone(r.Context());u:=*r.URL;u.Host=remote.Listener.Addr().String();clone.URL=&u;clone.Host="receiver.example.com"
   res,e:=base.RoundTrip(clone)
   if r.URL.Path==federation.ExecutionPath{sends.Add(1);if drop.Load()&&e==nil{_,_=io.Copy(io.Discard,res.Body);res.Body.Close();return nil,context.DeadlineExceeded}}
   return res,e
  });c.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse};return &c
 })};installClient()
 request:=func(s *server.Server,method,path,body,role string)*httptest.ResponseRecorder{
  r:=httptest.NewRequest(method,path,strings.NewReader(body));r.RemoteAddr="127.0.0.1:1234"
  switch role{case "admin":r.Header.Set("X-PUL-Admin-Token","fixture-operator");case "source":r.Header.Set("Authorization","Bearer "+token);r.Header.Set("X-PUL-App","source");case "other":r.Header.Set("Authorization","Bearer fixture-other-app");r.Header.Set("X-PUL-App","other")}
  w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,r);return w
 }
 execute:=func(op,key string,input map[string]any,want int)model.ExecutionResult{
  t.Helper();raw,_:=json.Marshal(model.ExecutionRequest{Caller:model.Caller{App:"source"},Operation:op,Connection:aliases[op],Environment:"local",Mode:"live",Input:input,IdempotencyKey:key})
  w:=request(source,"POST","/v1/execute",string(raw),"source");if w.Code!=want{t.Fatalf("source status=%d want=%d",w.Code,want)}
  var result model.ExecutionResult;_ = json.Unmarshal(w.Body.Bytes(),&result);return result
 }
 writeOp,readOp:=names[0],names[1]
 writeInput:=map[string]any{"owner":"Example","repo":"Checkout","title":"fixture"}
 pending:=execute(writeOp,"write-intent",writeInput,202)
 if sends.Load()!=0||providerCalls.Load()!=0{t.Fatal("preapproval effect")}
 if w:=request(source,"POST","/v1/approvals/"+pending.ApprovalID+"/approve","{}","admin");w.Code!=503{t.Fatal("source should preserve uncertain remote state",w.Code)}
 if sends.Load()!=1||providerCalls.Load()!=0{t.Fatal("destination write not independently pending")}
 var remoteApproval model.ApprovalRequest
 for _,a:=range bdb.ListApprovals(){if a.Status=="pending"{remoteApproval=a}}
 if remoteApproval.ID==""{t.Fatal("destination approval not persisted")}
 if w:=request(dest,"POST","/v1/approvals/"+remoteApproval.ID+"/approve","{}","admin");w.Code!=200||providerCalls.Load()!=1{t.Fatal("TLS provider write failed",w.Code)}
 observe:=func(id string,want string){
  t.Helper();w:=request(source,"GET","/v1/federation/executions/"+id+"/status","","source")
  if w.Code!=200||!strings.Contains(w.Body.String(),`"status":"`+want+`"`){t.Fatalf("reconciliation failed status=%d",w.Code)}
  if strings.Contains(w.Body.String(),"fixture-destination-provider"){t.Fatal("credential leaked")}
 }
 observe(pending.ReceiptID,"completed")
 if w:=request(source,"GET","/v1/federation/executions/"+pending.ReceiptID+"/status","","other");w.Code!=404{t.Fatal("foreign status access")}
 drop.Store(true)
 readInput:=map[string]any{"query":"fixture"}
 p:=execute(readOp,"read-intent",readInput,202)
 if w:=request(source,"POST","/v1/approvals/"+p.ApprovalID+"/approve","{}","admin");w.Code!=503||providerCalls.Load()!=2||sends.Load()!=2{t.Fatal("lost response after provider dispatch not retained",w.Code)}
 observe(p.ReceiptID,"completed")
 execute(readOp,"read-intent",readInput,409)
 if sends.Load()!=2||providerCalls.Load()!=2{t.Fatal("uncertain source replay dispatched")}
 drop.Store(false)
 rec,ok:=adb.GetReceipt(p.ReceiptID);if !ok{t.Fatal("source intent unavailable")}
 proof,e:=federation.ParseSignedDelegation(rec.FederationEnvelope);if e!=nil{t.Fatal(e)}
 raw,_:=json.Marshal(readInput)
 // Adversarial peer retransmits exact proof concurrently within the freshness
 // window. The receiver's existing SQLite reservation allows no second effect.
 var wg sync.WaitGroup
 for i:=0;i<8;i++{wg.Add(1);go func(){defer wg.Done();_ = left.Deliver(ctx,bid,proof,raw)}()}
 wg.Wait()
 if providerCalls.Load()!=2{t.Fatal("concurrent replay caused extra provider effect")}
 observe(p.ReceiptID,"completed")
 link:=sha256.Sum256([]byte("pul-federation-telemetry-v1\x00"+rec.FederationDigest))
 for _,s:=range []*server.Server{source,dest}{
  w:=request(s,"GET","/v1/telemetry","","admin")
  if w.Code!=200||!strings.Contains(w.Body.String(),hex.EncodeToString(link[:16]))||strings.Contains(w.Body.String(),token)||strings.Contains(w.Body.String(),"fixture-destination-provider"){t.Fatal("missing or unsafe cross-runtime telemetry")}
 }
 // Both runtimes reopen their durable state and trust from disk.
 remote.Close();if e=bdb.Close();e!=nil{t.Fatal(e)}
 bdb,e=sqlstore.Open(ctx,"sqlite",filepath.Join(bdir,"state.sqlite"));if e!=nil{t.Fatal(e)};defer bdb.Close()
 bv,e=secret.NewEncryptedFileStore(filepath.Join(bdir,"vault.json"));if e!=nil{t.Fatal(e)}
 bm=connections.New(bv,func(token string)connections.ScopedConnector{return &tlsProvider{client:provider.Client(),endpoint:provider.URL,token:token}})
 right,e=federation.New(bkey,[]federation.Peer{pa},ops);if e!=nil{t.Fatal(e)}
 if e=right.UseRevocations(bv);e!=nil{t.Fatal(e)};if e=right.InstallRoutes(bv,inbound,time.Now());e!=nil{t.Fatal(e)};if e=right.InstallOutboundRoutes(bv,nil,ops,time.Now());e!=nil{t.Fatal(e)}
 dest=server.NewWithConnections(bdb,br,bm);dest.EnableEvidenceSigner(bs);dest.EnableFederation(right)
 handler,e=dest.EnableFederationExecution("receiver.example.com");if e!=nil{t.Fatal(e)}
 remote=httptest.NewTLSServer(handler);defer remote.Close()
 if e=adb.Close();e!=nil{t.Fatal(e)}
 adb,e=sqlstore.Open(ctx,"sqlite",filepath.Join(adir,"state.sqlite"));if e!=nil{t.Fatal(e)};defer adb.Close()
 av,e=secret.NewEncryptedFileStore(filepath.Join(adir,"vault.json"));if e!=nil{t.Fatal(e)}
 am=connections.New(av,func(token string)connections.ScopedConnector{return &tlsProvider{forbidden:true,token:token}})
 left,e=federation.New(akey,[]federation.Peer{pb},ops);if e!=nil{t.Fatal(e)}
 if e=left.UseRevocations(av);e!=nil{t.Fatal(e)};if e=left.InstallRoutes(av,nil,time.Now());e!=nil{t.Fatal(e)};if e=left.InstallOutboundRoutes(av,outbound,ops,time.Now());e!=nil{t.Fatal(e)}
 source=server.NewWithConnections(adb,ar,am);source.EnableEvidenceSigner(as);source.EnableFederation(left)
 if _,e=source.EnableFederationExecution("source.example.com");e!=nil{t.Fatal(e)};installClient()
 observe(p.ReceiptID,"completed");execute(readOp,"read-intent",readInput,409)
 envelopePath:="/v1/federation/executions/"+p.ReceiptID+"/envelope"
 if w:=request(source,"GET",envelopePath,"","source");w.Code!=200{t.Fatal("historical envelope unavailable",w.Code)}else if exported,e:=federation.ParseSignedDelegation(w.Body.Bytes());e!=nil||model.Digest(exported)!=model.Digest(proof)||strings.Contains(w.Body.String(),token)||strings.Contains(w.Body.String(),"fixture-destination-provider"){t.Fatal("unsafe or mismatched envelope export")}
 if w:=request(source,"GET",envelopePath,"","other");w.Code!=404{t.Fatal("foreign envelope access")}
 _=left.Deliver(ctx,bid,proof,raw)
 if providerCalls.Load()!=2{t.Fatal("restart replay caused provider effect")}
 // Metadata discovery is scoped to the owning app and route.
 path:="/v1/operations?connection="+aliases[readOp]
 if w:=request(source,"GET",path,"","source");w.Code!=200||!strings.Contains(w.Body.String(),readOp){t.Fatal("own route not discoverable")}
 if w:=request(source,"GET",path,"","other");w.Code!=200||strings.Contains(w.Body.String(),readOp){t.Fatal("foreign route discoverable")}
 // Exercise both native MCP protocol revisions through the existing adapter.
 backend:=httptest.NewServer(source.Handler());defer backend.Close()
 gatewayTLS:=httptest.NewUnstartedServer(nil)
 gateway,e:=mcpadapter.NewRemoteHandler(backend.URL,gatewayTLS.Listener.Addr().String(),mcpadapter.RemoteLimits{});if e!=nil{t.Fatal(e)}
 gatewayTLS.Config.Handler=gateway;gatewayTLS.StartTLS();defer gatewayTLS.Close()
 name,_:=mcpadapter.ToolName(readOp)
 for _,version:=range []string{"2025-11-25","2026-07-28"}{
  before:=providerCalls.Load()
  c:=*gatewayTLS.Client();base:=c.Transport;c.Transport=localRT(func(r *http.Request)(*http.Response,error){r=r.Clone(r.Context());r.Header.Set("Authorization","Bearer "+token);return base.RoundTrip(r)})
  tr:=&mcp.StreamableClientTransport{Endpoint:gatewayTLS.URL+"/mcp/source",HTTPClient:&c,MaxRetries:-1,DisableStandaloneSSE:true}
  session,e:=mcp.NewClient(&mcp.Implementation{Name:"pul-federation-fixture",Version:"1"},nil).Connect(ctx,tr,&mcp.ClientSessionOptions{ProtocolVersion:version});if e!=nil{t.Fatal(e)}
  if session.InitializeResult().ProtocolVersion!=version{t.Fatal("MCP protocol fallback")}
  list,e:=session.ListTools(ctx,nil);if e!=nil{t.Fatal(e)};found:=false;for _,tool:=range list.Tools{if tool.Name==name{found=true}};if !found{t.Fatal("federated operation not listed")}
  r,e:=session.CallTool(ctx,&mcp.CallToolParams{Name:name,Arguments:map[string]any{"connection":aliases[readOp],"idempotencyKey":"mcp-"+version,"input":readInput}})
  if e!=nil||r==nil||r.IsError{t.Fatal("native MCP federation call failed")}
  var result mcpadapter.Result;encoded,_:=json.Marshal(r.StructuredContent);if json.Unmarshal(encoded,&result)!=nil||result.Status!="approval_required"||providerCalls.Load()!=before{t.Fatal("MCP approval boundary bypassed")}
  if w:=request(source,"POST","/v1/approvals/"+result.ApprovalID+"/approve","{}","admin");w.Code!=503||providerCalls.Load()!=before+1{t.Fatal("MCP approved transmission failed")}
  observe(result.ReceiptID,"completed");session.Close()
 }
 // Controlled end-to-end latency, including reservation, source approval,
 // TLS delivery, destination provider effect and signed status lookup.
 samples:=make([]float64,0,12);start:=time.Now()
 for i:=0;i<12;i++{tick:=time.Now();r:=execute(readOp,fmt.Sprintf("perf-%d",i),readInput,202);if w:=request(source,"POST","/v1/approvals/"+r.ApprovalID+"/approve","{}","admin");w.Code!=503{t.Fatal("performance fixture failed")};observe(r.ReceiptID,"completed");samples=append(samples,float64(time.Since(tick).Microseconds())/1000)}
 elapsed:=time.Since(start);sort.Float64s(samples)
 t.Logf("F21_PERF samples=%d p50_ms=%.3f p95_ms=%.3f p99_ms=%.3f ops_s=%.2f",len(samples),samples[5],samples[11],samples[11],float64(len(samples))/elapsed.Seconds())

}
