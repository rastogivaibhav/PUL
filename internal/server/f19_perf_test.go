package server

import(
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/json"
 "fmt"
 "errors"
 "net/http"
 "net/http/httptest"
 "runtime"
 "sort"
 "sync"
 "testing"
 "time"
 "github.com/modelcontextprotocol/go-sdk/mcp"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/mcpadapter"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/signedevidence"
)
type f19PerfReport struct{
 Workload string `json:"workload"`
 Samples int `json:"samples"`
 P50MS float64 `json:"p50Ms"`
 P95MS float64 `json:"p95Ms"`
 P99MS float64 `json:"p99Ms"`
 Throughput float64 `json:"opsPerSecond"`
 AllocatedBytes uint64 `json:"allocatedBytes"`
 HeapEndBytes uint64 `json:"heapEndBytes"`
 GoVersion string `json:"goVersion"`
 CPUs int `json:"cpus"`
}
func f19Report(t *testing.T,name string,durations []time.Duration,elapsed time.Duration,before runtime.MemStats){
 t.Helper();if len(durations)==0||elapsed<=0{t.Fatal("missing measurements")}
 sort.Slice(durations,func(i,j int)bool{return durations[i]<durations[j]})
 pct:=func(p int)float64{i:=(len(durations)*p+99)/100-1;return float64(durations[i])/float64(time.Millisecond)}
 var after runtime.MemStats;runtime.ReadMemStats(&after)
 report:=f19PerfReport{name,len(durations),pct(50),pct(95),pct(99),float64(len(durations))/elapsed.Seconds(),after.TotalAlloc-before.TotalAlloc,after.HeapAlloc,runtime.Version(),runtime.GOMAXPROCS(0)}
 raw,err:=json.Marshal(report);if err!=nil{t.Fatal(err)};fmt.Println("F19_PERF "+string(raw))
}
func TestF19PerformanceSQLite(t *testing.T){
 f19SQLitePerf(t,false)
 f19SQLitePerf(t,true)
}
func f19SQLitePerf(t *testing.T,signed bool){
 h:=f07Setup(t,"sqlite")
 h.s.st=&f19DiagnosticStore{StoreAPI:h.st,t:t}
 if signed{_,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)};signer,err:=signedevidence.NewSigner(priv);if err!=nil{t.Fatal(err)};h.s.EnableEvidenceSigner(signer)}
 // 4 workers, two app scopes, unique idempotency reservations. No HTTP
 // rate-limit bypass in production: this measures the internal durable path.
 const workers=4;const each=16
 durations:=make([]time.Duration,workers*each);var before runtime.MemStats;runtime.ReadMemStats(&before);started:=time.Now()
 var wg sync.WaitGroup
 for worker:=0;worker<workers;worker++{wg.Add(1);go func(i int){defer wg.Done();app:="a";if i%2==1{app="b"}
  for n:=0;n<each;n++{begin:=time.Now();res,code:=h.s.executeWithIdempotency(context.Background(),model.ExecutionRequest{Operation:"test.evidence.read",Caller:model.Caller{App:app},Input:map[string]any{"value":"fixture"},IdempotencyKey:fmt.Sprintf("perf-%d-%d",i,n)},begin);durations[i*each+n]=time.Since(begin);if code!=200||res.Status!=model.ExecCompleted{t.Errorf("durable workload failed: status=%d phase=%s",code,f19FailurePhase(res.Error))}}
 }(worker)}
 wg.Wait();elapsed:=time.Since(started)
 if h.c.calls.Load()!=workers*each{t.Fatal("incorrect dispatch count")}
 workload:="sqlite_contended_two_apps";if signed{workload="sqlite_signed_transitions_two_apps"}
 f19Report(t,workload,durations,elapsed,before)
 if signed{return}
 // Signing and independent verification of real scoped export snapshots.
 pub,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 signer,err:=signedevidence.NewSigner(priv);if err!=nil{t.Fatal(err)}
 h.s.EnableEvidenceSigner(signer);h.handler=h.s.Handler()
 trust:=map[string]ed25519.PublicKey{signedevidence.KeyID(pub):pub}
 durations=make([]time.Duration,16);runtime.ReadMemStats(&before);started=time.Now()
 for i:=range durations{begin:=time.Now();w:=h.call("GET","/v1/evidence/signed","","a");if w.Code!=200{t.Fatal("sign export failed",w.Code)};if err=signedevidence.Verify(w.Body.Bytes(),trust);err!=nil{t.Fatal("sign export verification failed",err)};durations[i]=time.Since(begin)}
 f19Report(t,"signed_export_and_verify_32_receipts",durations,time.Since(started),before)
}
func TestF19PerformanceRemote(t *testing.T){
 for _,version:=range []string{"2025-11-25","2026-07-28"}{t.Run(version,func(t *testing.T){f19RemotePerf(t,version)})}
}
func f19RemotePerf(t *testing.T,version string){
 h:=f05Setup(t,true);ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
 a,_:=h.st.GetApp("a");ta,tb:=model.GenerateToken(),model.GenerateToken();a.TokenHash=model.HashToken(ta)
 a.PolicyRules=[]model.PolicyRule{{Effect:"allow",Operation:"repo.github.search_code",Connection:"github:work"}}
 if err:=h.st.UpsertApp(a);err!=nil{t.Fatal(err)}
 b:=model.App{ID:"b",Environment:"local",Status:"active",TokenHash:model.HashToken(tb),AllowedOperations:[]string{"repo.github.search_code"}}
 if err:=h.st.UpsertApp(b);err!=nil{t.Fatal(err)}
 if _,err:=h.broker.Create(ctx,connections.Connection{ID:"github:other",Provider:"github",AppID:"b",Environment:"local",Operations:[]string{"repo.github.search_code"}},"fixture-other");err!=nil{t.Fatal(err)}
 backend:=httptest.NewServer(h.s.Handler());defer backend.Close()
 tlsServer:=httptest.NewUnstartedServer(nil)
 gateway,err:=mcpadapter.NewRemoteHandler(backend.URL,tlsServer.Listener.Addr().String(),mcpadapter.RemoteLimits{RequestsPerSecond:128,AppRequestsPerSecond:64});if err!=nil{t.Fatal(err)}
 tlsServer.Config.Handler=gateway;tlsServer.StartTLS();defer tlsServer.Close()
 connect:=func(app,token string)*mcp.ClientSession{
  client:=*tlsServer.Client();client.Transport=f18BearerTransport{client.Transport,token};client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
  tr:=&mcp.StreamableClientTransport{Endpoint:tlsServer.URL+"/mcp/"+app,HTTPClient:&client,MaxRetries:-1,DisableStandaloneSSE:true}
  c:=mcp.NewClient(&mcp.Implementation{Name:"pul-perf-fixture",Version:"1"},nil)
  session,e:=c.Connect(ctx,tr,&mcp.ClientSessionOptions{ProtocolVersion:version});if e!=nil{t.Fatal("SDK initialization failed",e)}
  if session.InitializeResult().ProtocolVersion!=version{t.Fatal("protocol fallback")};return session
 }
 sa,sb:=connect("a",ta),connect("b",tb);defer sa.Close();defer sb.Close()
 read,_:=mcpadapter.ToolName("repo.github.search_code")
 const each=12;durations:=make([]time.Duration,2*each);var before runtime.MemStats;runtime.ReadMemStats(&before);started:=time.Now()
 var wg sync.WaitGroup
 for i,session:=range []*mcp.ClientSession{sa,sb}{wg.Add(1);go func(worker int,s *mcp.ClientSession){defer wg.Done();conn:="github:work";if worker==1{conn="github:other"}
  for n:=0;n<each;n++{begin:=time.Now();r,e:=s.CallTool(ctx,&mcp.CallToolParams{Name:read,Arguments:map[string]any{"connection":conn,"input":map[string]any{"query":"fixture"},"idempotencyKey":fmt.Sprintf("perf-%d-%d",worker,n)}});durations[worker*each+n]=time.Since(begin);if e!=nil||r==nil||r.IsError{t.Error("remote workload failed");continue};raw,_:=json.Marshal(r.StructuredContent);var result map[string]any;if json.Unmarshal(raw,&result)!=nil||result["status"]!="completed"{t.Error("remote result incomplete")}}
 }(i,session)}
 wg.Wait();if h.calls.Load()!=2*each{t.Fatal("incorrect remote dispatch count")}
 f19Report(t,"remote_mcp_"+version,durations,time.Since(started),before)
 for _,app:=range []string{"a","b"}{events:=h.s.telemetry.Snapshot(app,time.Now());links:=map[string]bool{};n:=0;for _,event:=range events{if event.Stage=="execution"{n++;if event.MCPLink==""{t.Fatal("missing native MCP correlation")};links[event.MCPLink]=true}};if n!=each{t.Fatal("missing execution telemetry")};if version=="2025-11-25"&&len(links)!=1||version=="2026-07-28"&&len(links)!=each{t.Fatal("incorrect session or per-request correlation")}}
}

// Test-only storage diagnostics. Never print SQL, paths, request data,
// idempotency keys, receipt contents or driver error strings.
type f19DiagnosticStore struct{StoreAPI;t *testing.T}
func(d *f19DiagnosticStore)report(phase string,e error){
 if e==nil{return};var coded interface{Code()int};code:=0;if errors.As(e,&coded){code=coded.Code()}
 d.t.Errorf("F19 durable storage failure: phase=%s sqlite_extended_code=%d",phase,code)
}
func(d *f19DiagnosticStore)ReserveIdempotency(app,key,id,op,hash string)(model.Receipt,bool,error){
 r,ok,e:=d.StoreAPI.ReserveIdempotency(app,key,id,op,hash);d.report("reservation",e);return r,ok,e
}
func(d *f19DiagnosticStore)SaveReceipt(r model.Receipt)error{e:=d.StoreAPI.SaveReceipt(r);d.report("receipt_write",e);return e}
func f19FailurePhase(message string)string{
 switch message{case "execution reservation failed":return "reservation";case "dispatch intent persistence failed":return "dispatch_intent";case "execution evidence persistence failed":return "terminal_evidence";default:return "other"}
}
