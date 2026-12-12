package server

import (
 "bytes"
 "context"
 "encoding/json"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "net/http/httptest"
 "net/http"
 "sync/atomic"
 "github.com/vaibhav/pul/internal/connector"

 "github.com/modelcontextprotocol/go-sdk/mcp"
 "github.com/vaibhav/pul/internal/mcpadapter"
 "github.com/vaibhav/pul/internal/model"
)

func nativeMCPBinary(t *testing.T)string{
 t.Helper();path:=os.Getenv("PUL_F12_BINARY");if path==""{if os.Getenv("PUL_REQUIRE_F12_BINARY")=="true"{t.Fatal("native binary required")};t.Skip("native binary exercised by dedicated F12 matrix")}
 abs,err:=filepath.Abs(path);if err!=nil{t.Fatal(err)};if _,err=os.Stat(abs);err!=nil{t.Fatal("native binary unavailable")};return abs
}
func f12CleanEnv()[]string{
 // Use a positive allowlist. Never forward runtime operator credentials or
 // CI secrets. Windows needs SystemRoot and a temporary directory.
 env:=[]string{}
 for _,key:=range []string{"SystemRoot","WINDIR","TEMP","TMP","TMPDIR","HOME","USERPROFILE","LANG","LC_ALL"}{if v:=os.Getenv(key);v!=""{env=append(env,key+"="+v)}}
 return env
}
func f12Result(t *testing.T,result *mcp.CallToolResult,err error)map[string]any{
 t.Helper();if err!=nil||result==nil{t.Fatalf("unexpected tool protocol error: %v",err)}
 raw,e:=json.Marshal(result.StructuredContent);if e!=nil{t.Fatal(e)}
 var data map[string]any;if json.Unmarshal(raw,&data)!=nil||data==nil{t.Fatal("missing structured result")}
 return data
}
func TestF12StdioBothRevisions(t *testing.T){
 bin:=nativeMCPBinary(t)
 for _,revision:=range []string{"2025-11-25","2026-07-28"}{t.Run(revision,func(t *testing.T){
  h:=f05Setup(t,true);app,_:=h.st.GetApp("a");token:=model.GenerateToken();app.TokenHash=model.HashToken(token)
  app.PolicyRules=[]model.PolicyRule{{Effect:"allow",Operation:"repo.github.search_code",Connection:"github:work"},{Effect:"approval",Operation:"repo.github.create_issue",Connection:"github:work",Resources:map[string]string{"repository":"example/checkout"}}}
  if err:=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
  // Parent holds fixture secrets. Client launch environment is explicitly
  // allowlisted and has neither operator nor provider credentials.
  t.Setenv("PUL_CONNECTOR_GITHUB_TOKEN","fixture-provider-secret")
  path:=filepath.Join(t.TempDir(),"app.token");if err:=os.WriteFile(path,[]byte(token+"\n"),0600);err!=nil{t.Fatal(err)}
  srv:=httptest.NewServer(h.s.Handler());defer srv.Close()
  ctx,cancel:=context.WithTimeout(context.Background(),40*time.Second);defer cancel()
  cmd:=exec.CommandContext(ctx,bin,"mcp","serve","--app","a","--token-file",path,"--runtime",srv.URL)
  cmd.Env=f12CleanEnv();var stderr bytes.Buffer;cmd.Stderr=&stderr
  for _,entry:=range cmd.Env{if strings.Contains(entry,"fixture-provider-secret")||strings.Contains(entry,"fixture-operator")||strings.Contains(entry,token){t.Fatal("secret in child environment")}}
  client:=mcp.NewClient(&mcp.Implementation{Name:"pul-conformance",Version:"1"},nil)
  session,err:=client.Connect(ctx,&mcp.CommandTransport{Command:cmd,MaxLineLength:1<<20},&mcp.ClientSessionOptions{ProtocolVersion:revision});if err!=nil{t.Fatal("SDK connect failed: ",err)}
  defer session.Close()
  if session.InitializeResult().ProtocolVersion!=revision{t.Fatal("wrong negotiated protocol")}
  listed,err:=session.ListTools(ctx,nil);if err!=nil{t.Fatal(err)}
  read,_:=mcpadapter.ToolName("repo.github.search_code");write,_:=mcpadapter.ToolName("repo.github.create_issue")
  want:=map[string]bool{read:true,write:true,"pul_discover":true,"pul_receipt":true}
  if len(listed.Tools)!=len(want){t.Fatalf("expected scoped tools, got %d",len(listed.Tools))}
  for _,tool:=range listed.Tools{if !want[tool.Name]||tool.InputSchema==nil{t.Fatal("unexpected or untyped tool")}}
  call:=func(name string,args any)(*mcp.CallToolResult,error){return session.CallTool(ctx,&mcp.CallToolParams{Name:name,Arguments:args})}
  r,e:=call(read,map[string]any{"connection":"github:work","input":map[string]any{"query":"fixture"},"idempotencyKey":"r1"})
  data:=f12Result(t,r,e);if r.IsError||data["status"]!="completed"||data["providerEffect"]!="confirmed_success"||h.calls.Load()!=1{t.Fatal("SDK read outcome incorrect")}
  r,e=call(write,map[string]any{"connection":"github:work","input":map[string]any{"owner":"example","repo":"checkout","title":"fixture"},"idempotencyKey":"w1"})
  data=f12Result(t,r,e);if r.IsError||data["status"]!="approval_required"||data["providerEffect"]!="not_attempted"||data["approvalId"]==nil||h.calls.Load()!=1{t.Fatal("pending approval misrepresented")}
  receipt:=data["receiptId"].(string)
  r,e=call("pul_receipt",map[string]any{"receiptId":receipt});data=f12Result(t,r,e);if r.IsError||data["status"]!="approval_required"{t.Fatal("scoped receipt unavailable")}
  r,e=call(write,map[string]any{"connection":"github:work","input":map[string]any{"owner":"example","repo":"other","title":"fixture"},"idempotencyKey":"w2"});data=f12Result(t,r,e);if !r.IsError||data["status"]!="denied"||h.calls.Load()!=1{t.Fatal("resource restriction bypass")}
  r,e=call(read,map[string]any{"connection":"github:work","input":map[string]any{"query":"fixture"},"caller":map[string]any{"app":"b"}});data=f12Result(t,r,e);if !r.IsError||h.calls.Load()!=1{t.Fatal("forged caller accepted")}
  r,e=call(read,map[string]any{"connection":"github:work","input":map[string]any{}});data=f12Result(t,r,e);if !r.IsError||h.calls.Load()!=1{t.Fatal("malformed input accepted")}
  if _,err=call("pul_approve",map[string]any{});err==nil{t.Fatal("unknown/admin tool not protocol error")}
  // Store a foreign receipt, then check actual SDK path cannot retrieve it.
  if err=h.st.SaveReceipt(model.Receipt{ID:"rec_987654321",App:"b",ExecutionStatus:model.ExecCompleted,Mode:"live",ProviderEffect:"confirmed_success",Timestamp:time.Now()});err!=nil{t.Fatal(err)}
  r,e=call("pul_receipt",map[string]any{"receiptId":"rec_987654321"});data=f12Result(t,r,e);if !r.IsError||data["receiptId"]!=nil{t.Fatal("foreign receipt disclosed")}
  app.PolicyRules=[]model.PolicyRule{};app.PolicyRevision++;if err=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
  listed,err=session.ListTools(ctx,nil);if err!=nil||len(listed.Tools)!=2{t.Fatal("stale grants in SDK tool list")}
  if _,err=call(read,map[string]any{"connection":"github:work","input":map[string]any{"query":"fixture"}});err==nil||h.calls.Load()!=1{t.Fatal("stale grant invoked")}
  if err=session.Close();err!=nil{t.Fatal("stdio close failed")}
  if strings.Contains(stderr.String(),token)||strings.Contains(stderr.String(),"fixture-provider-secret")||strings.Contains(stderr.String(),"fixture-operator"){t.Fatal("secret in stderr")}
 })}
}
func TestF12StdioFramePurityAndContaminatedEnvironment(t *testing.T){
 bin:=nativeMCPBinary(t);h:=f05Setup(t,false);app,_:=h.st.GetApp("a");token:=model.GenerateToken();app.TokenHash=model.HashToken(token);if err:=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 path:=filepath.Join(t.TempDir(),"app.token");if err:=os.WriteFile(path,[]byte(token),0600);err!=nil{t.Fatal(err)}
 srv:=httptest.NewServer(h.s.Handler());defer srv.Close()
 args:=[]string{"mcp","serve","--app","a","--token-file",path,"--runtime",srv.URL}
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,bin,args...);cmd.Env=append(f12CleanEnv(),"PUL_ADMIN_TOKEN=fixture-private-operator","PUL_CONNECTOR_GITHUB_TOKEN=fixture-private-provider");var stderr bytes.Buffer;cmd.Stderr=&stderr
 out,err:=cmd.Output();if err==nil||len(out)!=0||strings.Contains(stderr.String(),"fixture-private"){t.Fatal("contaminated environment accepted or leaked")}
 // Directly inspect stdout frames in addition to the SDK client test.
 cmd=exec.CommandContext(ctx,bin,args...);cmd.Env=f12CleanEnv();stderr.Reset();cmd.Stderr=&stderr
 stdin,err:=cmd.StdinPipe();if err!=nil{t.Fatal(err)}
 stdout,err:=cmd.StdoutPipe();if err!=nil{t.Fatal(err)};if err=cmd.Start();err!=nil{t.Fatal(err)}
 defer func(){_ = cmd.Process.Kill();_ = cmd.Wait()}()
 // Keep stdin open until reply arrives. No handcrafted server implementation:
 // this is a wire-level assertion on the official SDK transport.
 if _,err=stdin.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"fixture","version":"1"}}}`+"\n"));err!=nil{t.Fatal(err)}
 decoder:=json.NewDecoder(stdout);var response map[string]any;if err=decoder.Decode(&response);err!=nil||response["jsonrpc"]!="2.0"||response["id"]!=float64(1)||response["result"]==nil{t.Fatal("stdout not a valid initialization response")}
 if _,err=stdin.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"+`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`+"\n"));err!=nil{t.Fatal(err)}
 response=nil;if err=decoder.Decode(&response);err!=nil||response["jsonrpc"]!="2.0"||response["id"]!=float64(2)||response["result"]==nil{t.Fatal("stdout not a valid tool list")}
 if _,err=stdin.Write([]byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"pul_receipt","arguments":{"receiptId":"rec_1","receiptId":"rec_2"}}}`+"\n"));err!=nil{t.Fatal(err)}
 response=nil;if err=decoder.Decode(&response);err!=nil||response["id"]!=float64(3){t.Fatal("duplicate argument response invalid")}
 result,_:=response["result"].(map[string]any);if result["isError"]!=true{t.Fatal("duplicate argument accepted")}
 _=stdin.Close()
 // Any additional stdout after the final response must also be valid JSON.
 for{response=nil;err=decoder.Decode(&response);if err!=nil{break};if response["jsonrpc"]!="2.0"{t.Fatal("non-protocol stdout")}}
 if err.Error()!="EOF"{t.Fatal("invalid trailing stdout")}
 if err=cmd.Wait();err!=nil{t.Fatal("stdio process shutdown failed")}
 if strings.Contains(stderr.String(),token){t.Fatal("secret in stderr")}
}

func TestF12StdioProjectedReadAndSecrets(t *testing.T){
 bin:=nativeMCPBinary(t);token:=model.GenerateToken();var calls atomic.Int32
 op:=connector.Describe(model.Operation{Name:"repo.github.search_code",Provider:"github",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone,Description:"Search code"})
 // HTTP contract fixture containing hostile provider payload; the previous
 // subprocess test independently exercises the actual PUL policy runtime.
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+token||r.Header.Get("X-PUL-App")!="a"||r.Header.Get("X-PUL-Admin-Token")!=""{t.Error("wrong credential");w.WriteHeader(401);return}
  w.Header().Set("Content-Type","application/json")
  switch r.URL.Path{
  case "/v1/operations":json.NewEncoder(w).Encode([]model.Operation{op})
  case "/v1/execute":calls.Add(1)
   var req model.ExecutionRequest;if json.NewDecoder(r.Body).Decode(&req)!=nil||req.Caller.App!="a"||req.Mode!="live"||req.Connection!="github:work"{t.Error("invalid request")}
   json.NewEncoder(w).Encode(model.ExecutionResult{Status:model.ExecCompleted,Mode:"live",ProviderEffect:"confirmed_success",ReceiptID:"rec_123",Error:"fixture-private-operator",Output:map[string]any{"total_count":2,"items":[]any{map[string]any{"path":"src/main.go","repository":map[string]any{"full_name":"example/project","secret":"fixture-private-provider"},"text":token},map[string]any{"path":"ghp_fixture-private-provider","sha":"fixture-private-operator"}},"token":token,"body":"fixture-private-provider"}})
  default:w.WriteHeader(404)
  }
 }));defer srv.Close()
 path:=filepath.Join(t.TempDir(),"app.token");if err:=os.WriteFile(path,[]byte(token),0600);err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithTimeout(context.Background(),25*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,bin,"mcp","serve","--app","a","--token-file",path,"--runtime",srv.URL);cmd.Env=f12CleanEnv();var stderr bytes.Buffer;cmd.Stderr=&stderr
 client:=mcp.NewClient(&mcp.Implementation{Name:"pul-security-fixture",Version:"1"},nil)
 session,err:=client.Connect(ctx,&mcp.CommandTransport{Command:cmd,MaxLineLength:1<<20},&mcp.ClientSessionOptions{ProtocolVersion:"2026-07-28"});if err!=nil{t.Fatal(err)};defer session.Close()
 name,_:=mcpadapter.ToolName(op.Name)
 res,err:=session.CallTool(ctx,&mcp.CallToolParams{Name:name,Arguments:map[string]any{"connection":"github:work","input":map[string]any{"query":"fixture"}}})
 data:=f12Result(t,res,err);if res.IsError||data["status"]!="completed"||data["dataPolicy"]!="allowlisted_metadata_only"||calls.Load()!=1{t.Fatal("projected result unavailable")}
 raw,err:=json.Marshal(res);if err!=nil{t.Fatal(err)}
 for _,bad:=range []string{token,"fixture-private-operator","fixture-private-provider"}{if strings.Contains(string(raw),bad){t.Fatal("credential in SDK tool result")}}
 if !strings.Contains(string(raw),"src/main.go")||!strings.Contains(string(raw),"example/project"){t.Fatal("read data projection missing")}
 if err=session.Close();err!=nil{t.Fatal(err)}
 if strings.Contains(stderr.String(),token)||strings.Contains(stderr.String(),"fixture-private"){t.Fatal("credential in stderr")}
}
