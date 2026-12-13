package server
import(
 "context"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "sync/atomic"
 "testing"
 "net/http/httptest"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/recording"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
 pulclient "github.com/vaibhav/pul/sdk/go"
)
type f17Connector struct{f05Connector}
func(c *f17Connector) Execute(_ context.Context,req model.ExecutionRequest)(map[string]any,error){
 c.calls.Add(1);if req.Input["query"]=="fail"{return nil,connector.HTTPError("github",429)};if req.Input["query"]=="malformed"{return nil,connector.MalformedResponse("github",200)}
 return map[string]any{"count":2,"secret":"private-canary"},nil
}
func TestF17RuntimeCaptureReplay(t *testing.T){
 h:=f05Setup(t,true);root:=t.TempDir();dir:=filepath.Join(root,"records");if err:=os.Mkdir(dir,0700);err!=nil{t.Fatal(err)}
 key:=filepath.Join(root,"key");if err:=os.WriteFile(key,[]byte(strings.Repeat("a",64)),0600);err!=nil{t.Fatal(err)}
 rs,err:=recording.Open(dir,key,recording.Scope{App:"a",Operation:"repo.github.search_code",Connection:"github:work"});if err!=nil{t.Fatal(err)};defer rs.Close()
 var calls atomic.Int32;spy:=&f17Connector{f05Connector{calls:&calls,provider:"github"}}
 vault,err:=secret.NewEncryptedFileStore(filepath.Join(root,"vault.json"));if err!=nil{t.Fatal(err)}
 broker:=connections.New(vault,func(string)connections.ScopedConnector{return spy})
 if _,err=broker.Create(context.Background(),connections.Connection{ID:"github:work",Provider:"github",AppID:"a",Environment:"local",Operations:[]string{"repo.github.search_code"}},"fixture-provider");err!=nil{t.Fatal(err)}
 h.s=NewWithConnections(h.st,connector.NewRegistry(spy),broker);h.s.EnableRecordings(rs)
 live:=f13Call(t,h,"live","","fixture","live",200);if live.Status!=model.ExecCompleted{t.Fatal("live failed")}
 failed:=f13Call(t,h,"live","","fail","live-fail",503);if failed.Status!=model.ExecUncertain{t.Fatal("live uncertainty lost")}
 bad:=f13Call(t,h,"live","","malformed","live-malformed",503);if bad.Status!=model.ExecUncertain{t.Fatal("malformed response lost uncertainty")}
 if calls.Load()!=3{t.Fatal("unexpected dispatch")}
 entries,err:=os.ReadDir(dir);if err!=nil||len(entries)!=4{t.Fatal("recordings missing")}
 for _,e:=range entries{raw,err:=os.ReadFile(filepath.Join(dir,e.Name()));if err!=nil||strings.Contains(string(raw),"private-canary"){t.Fatal("unsafe persistence")}}
 // Local metadata remains available; no provider dispatch is permitted.
 replay:=f13Call(t,h,"replay","recorded","fixture","replay",200)
 if replay.Status!=model.ExecSimulated||replay.ProviderEffect!="none_simulated"||replay.Output["source"]!="recorded"{t.Fatal("recorded replay incorrect")}
 fail:=f13Call(t,h,"replay","recorded","fail","replay-fail",422)
 if fail.Status!=model.ExecSimulated||fail.ErrorCode!="fixture_rate_limited"||fail.ProviderEffect!="none_simulated"{t.Fatal("failure replay incorrect")}
 malformed:=f13Call(t,h,"replay","recorded","malformed","replay-malformed",422);if malformed.Status!=model.ExecSimulated||malformed.ErrorCode!="fixture_malformed_response"||malformed.ProviderEffect!="none_simulated"{t.Fatal("malformed replay incorrect")}
 f13Call(t,h,"replay","recorded","missing","missing",404)
 if calls.Load()!=3{t.Fatal("offline replay dispatched")}
 // Exercise the real SDKs when their build prerequisites are present.
 if os.Getenv("PUL_F17_SDK_TEST")=="true"{
  app,_:=h.st.GetApp("a");token:=model.GenerateToken();app.TokenHash=model.HashToken(token);if err=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
  srv:=httptest.NewServer(h.s.Handler());defer srv.Close()
  c,err:=pulclient.New(srv.URL,"a",token);if err!=nil{t.Fatal(err)}
  r,err:=c.ReplayRecorded(context.Background(),"repo.github.search_code","github:work",map[string]any{"query":"fixture"},"f17-go");if err!=nil||r.Confirmed()||r.Status!="simulated"{t.Fatal("Go recorded replay failed")}
  for _,lang:=range []string{"python","typescript"}{r:=f16External(t,lang,srv.URL,token,"recorded");if r.Status!="simulated"||r.Confirmed(){t.Fatal("SDK replay failed")}}
  // The same script shipped by the dedicated action asserts actual recorded responses.
  script,err:=filepath.Abs("../../actions/recorded-replay/assert_replay.py");if err!=nil{t.Fatal(err)}
  for _,scenario:=range []struct{query,expected,count string;pass bool}{{"fixture","success","2",true},{"fixture","success","3",false},{"malformed","fixture_malformed_response","",true}}{
   input:=filepath.Join(root,"input.json");if err=os.WriteFile(input,[]byte(`{"query":"`+scenario.query+`"}`),0600);err!=nil{t.Fatal(err)}
   cmd:=exec.Command("python3",script);cmd.Env=append(os.Environ(),"GITHUB_WORKSPACE="+root,"PUL_REPLAY_ENDPOINT="+srv.URL,"PUL_REPLAY_APP=a","PUL_REPLAY_APP_TOKEN="+token,"PUL_REPLAY_OPERATION=repo.github.search_code","PUL_REPLAY_CONNECTION=github:work","PUL_REPLAY_REQUEST_FILE=input.json","PUL_REPLAY_EXPECTED="+scenario.expected,"PUL_REPLAY_EXPECTED_COUNT="+scenario.count)
   raw,err:=cmd.CombinedOutput();if (err==nil)!=scenario.pass||strings.Contains(string(raw),token)||strings.Contains(string(raw),"private-canary"){t.Fatal("recorded action assertion mismatch")}
  }
  app.TokenHash=model.HashToken("fixture-app");if err=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 }
 if calls.Load()!=3{t.Fatal("SDK dispatched")}
 f13Call(t,h,"replay","recorded","fixture","replay",200)
 app,_:=h.st.GetApp("a");app.ApprovalRequired=[]string{"repo.github.search_code"};if err=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 f13Call(t,h,"replay","recorded","fixture","requires-approval",403)
 f13Call(t,h,"replay","recorded","fixture","replay",409)
 app.ApprovalRequired=nil;if err=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 if _,err=broker.Rotate(context.Background(),"github:work","replacement",nil);err!=nil{t.Fatal(err)}
 f13Call(t,h,"replay","recorded","fixture","rotated",404)
 f13Call(t,h,"replay","recorded","fixture","replay",409)
 f13Call(t,h,"live","","fixture","live-new-generation",200)
 f13Call(t,h,"replay","recorded","fixture","replay-new-generation",200)
 f13Call(t,h,"replay","recorded","fixture","replay",409)
 if _,err=broker.Revoke("github:work");err!=nil{t.Fatal(err)}
 f13Call(t,h,"replay","recorded","fixture","revoked",400)
 f13Call(t,h,"replay","recorded","fixture","replay",409)
 if calls.Load()!=4{t.Fatal("revoked replay dispatched")}
}
