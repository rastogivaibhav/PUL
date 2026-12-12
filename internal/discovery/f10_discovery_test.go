package discovery

import(
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"
 "context"
 "time"

 gh "github.com/vaibhav/pul/connectors/github"
 "github.com/vaibhav/pul/connectors/gmail"
 "github.com/vaibhav/pul/connectors/jira"
 "github.com/vaibhav/pul/connectors/slack"
 "github.com/vaibhav/pul/connectors/rest"
 "github.com/vaibhav/pul/connectors/servicenow"
 "github.com/vaibhav/pul/connectors/publicdata"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
)
func nativeOps()[]model.Operation{return connector.NewRegistry(gh.New(),gmail.New(),jira.New(),slack.New(),rest.New(),servicenow.New(),publicdata.New("ons",nil),publicdata.New("environment_agency",nil),publicdata.New("companies_house",nil)).Operations()}
func TestF10T02StableSearchPages(t *testing.T){
 ops:=nativeOps();all,err:=Search(ops,"","","","scope-a","",100);if err!=nil{t.Fatal(err)}
 if len(all.Operations)!=24{t.Fatal("native inventory mismatch")}
 var seen []string;token:=""
 for i:=0;i<24;i++{page,err:=Search(ops,"","","","scope-a",token,3);if err!=nil{t.Fatal(err)};for _,op:=range page.Operations{seen=append(seen,op.Name)};token=page.NextPageToken;if token==""{break}}
 if len(seen)!=len(all.Operations){t.Fatal("pagination lost results")};for i,name:=range seen{if name!=all.Operations[i].Name{t.Fatal("unstable ordering")}}
 first,_:=Search(ops,"","","","scope-a","",2)
 repeated,_:=Search(ops,"","","","scope-a","",2);if repeated.NextPageToken!=first.NextPageToken{t.Fatal("nondeterministic token")}
 for _,scope:=range []string{"scope-b","scope-a"}{q:="";if scope=="scope-a"{q="jira"};if _,err:=Search(ops,q,"","",scope,first.NextPageToken,2);err==nil{t.Fatal("stale/cross-scope page accepted")}}
 result,_:=Search(ops,"create issue","github","","scope-a","",10);if len(result.Operations)==0||result.Operations[0].Name!="repo.github.create_issue"{t.Fatal("lexical search failed")}
 result,_=Search(ops,"repo.github.comment_issue","","","scope-a","",10);if len(result.Operations)!=1||result.Operations[0].Name!="repo.github.comment_issue"{t.Fatal("exact ID failed")}
}
func TestF10T03AllNativeExamplesValidate(t *testing.T){
 for _,op:=range nativeOps(){t.Run(op.Name,func(t *testing.T){
  example,ok:=Example(op);if !ok||connector.ValidateInput(op,example)!=nil{t.Fatal("missing or invalid example")}
  desc:=Describe(op);if desc.OutputSchema==nil||desc.ConnectionRequirement==""||op.Version==""||op.Maturity==""{t.Fatal("missing description")}
  for _,lang:=range []string{"curl","python","typescript","go","mcp"}{
   sample,err:=Generate(op,lang)
   if op.Name=="api.rest.post"{if err==nil{t.Fatal("blocked runtime write advertised as executable")};continue}
   if err!=nil||sample.Code==""{t.Fatal("missing snippet")}
   if lang=="mcp"{var m map[string]any;if json.Unmarshal([]byte(sample.Code),&m)!=nil||sample.Protocol!="legacy-pul-http-mcp-bridge"||connector.ValidateInput(op,m["input"].(map[string]any))!=nil{t.Fatal("bad MCP bridge sample")}}
  }
 })}
}
func TestF10T05SamplesNeverEmbedCredentialOrPolicyValues(t *testing.T){
 t.Setenv("PUL_APP_TOKEN","fixture-private-token");t.Setenv("PUL_ADMIN_TOKEN","fixture-operator-token")
 for _,op:=range nativeOps(){if op.Name=="api.rest.post"{continue};for _,lang:=range []string{"curl","python","typescript","go","mcp"}{
  first,err:=Generate(op,lang);if err!=nil{t.Fatal(err)}
  second,_:=Generate(op,lang)
  if first.Code!=second.Code{t.Fatal("nondeterministic sample")}
  for _,bad:=range []string{"fixture-private-token","fixture-operator-token","X-PUL-Admin-Token","tokenHash","https://api.github.com","https://gmail.googleapis.com"}{if strings.Contains(first.Code,bad){t.Fatal("credential or direct provider bypass in sample")}}
 }}
}
// These are actual generated programs run against loopback fixture HTTP, not
// provider traffic. CI requires curl, python3, node and Go for this test.
func TestF10T04GeneratedProgramsRunAgainstFixture(t *testing.T){
 op:=connector.Describe(gh.New().Operations()[0]);calls:=0
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls++;if r.URL.Path!="/v1/execute"||r.Method!="POST"||r.Header.Get("Authorization")!="Bearer fixture-app-token"{t.Error("generated request mismatch")}
  var req model.ExecutionRequest
  if json.NewDecoder(r.Body).Decode(&req)!=nil||req.Operation!=op.Name||req.Connection!="github:example"||req.Mode!="live"||connector.ValidateInput(op,req.Input)!=nil{t.Error("generated body mismatch")}
  w.Header().Set("Content-Type","application/json");w.Write([]byte(`{"status":"completed","providerEffect":"confirmed_success"}`))
 }));defer srv.Close()
 for _,lang:=range []string{"curl","python","typescript","go"}{t.Run(lang,func(t *testing.T){
  sample,err:=Generate(op,lang);if err!=nil{t.Fatal(err)}
  code:=strings.ReplaceAll(sample.Code,"http://127.0.0.1:8080",srv.URL)
  dir:=t.TempDir();var tool string;var args []string
  switch lang{case "curl":tool="sh";args=[]string{"-c",code}
  case "python":tool="python3";args=[]string{"-c",code}
  case "typescript":tool="node";args=[]string{"--input-type=module","-e",code}
  case "go":tool="go";path:=filepath.Join(dir,"main.go");if err:=os.WriteFile(path,[]byte(code),0600);err!=nil{t.Fatal(err)};args=[]string{"run",path}}
  if _,err:=exec.LookPath(tool);err!=nil{if os.Getenv("PUL_REQUIRE_SNIPPET_TOOLS")=="true"{t.Fatal("required fixture interpreter unavailable")};t.Skip("fixture interpreter unavailable")}
  ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
  cmd:=exec.CommandContext(ctx,tool,args...);cmd.Env=append(os.Environ(),"PUL_APP_TOKEN=fixture-app-token");out,err:=cmd.CombinedOutput();if err!=nil||!strings.Contains(string(out),"completed"){t.Fatalf("generated %s program failed: %v",lang,err)}
 })}
 if os.Getenv("PUL_REQUIRE_SNIPPET_TOOLS")=="true"&&calls!=4{t.Fatal("not all generated programs executed")}
}
