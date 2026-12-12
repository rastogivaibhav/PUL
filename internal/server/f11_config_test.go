package server

import(
 "encoding/json"
 "net/http/httptest"
 "strings"
 "sync"
 "sync/atomic"
 "testing"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/project"
 "github.com/vaibhav/pul/internal/policy"
)
const f11YAML=`version: 1
project: checkout
connections: {gh: 'github:work'}
profiles:
  agent:
    allow: [{operation: repo.github.search_code, connection: gh}]
    approval: [{operation: repo.github.create_issue, connection: gh, resources: {repository: example/project}}]
    deny: [{operation: repo.github.create_issue, connection: gh, resources: {repository: example/other}}]
`
func f11Request()map[string]any{return map[string]any{"yaml":f11YAML,"app":"a","profile":"agent","bindings":map[string]string{"gh":"github:work"}}}
func f11Call(h *f05Harness,path string,payload map[string]any,role string)*httptest.ResponseRecorder{b,_:=json.Marshal(payload);return h.call(path,string(b),role)}
func f11Plan(t *testing.T,h *f05Harness,payload map[string]any)project.Plan{
 t.Helper();w:=f11Call(h,"/v1/config/plan",payload,"admin");if w.Code!=200{t.Fatalf("plan failed: %d",w.Code)}
 var plan project.Plan;if err:=json.Unmarshal(w.Body.Bytes(),&plan);err!=nil||plan.Digest==""{t.Fatal("invalid plan result")}
 return plan
}
func f11ApplyRequest(payload map[string]any,plan project.Plan)map[string]any{
 copy:=map[string]any{};for k,v:=range payload{copy[k]=v};copy["confirm"]=true;copy["expectedRevision"]=plan.BaseRevision;copy["planDigest"]=plan.Digest;return copy
}
func TestF11T02PlanReadOnlyAndDeterministic(t *testing.T){
 for _,sqlite:=range []bool{false,true}{
  h:=f05Setup(t,sqlite);before,_:=h.st.GetApp("a");a:=f11Plan(t,h,f11Request());b:=f11Plan(t,h,f11Request());after,_:=h.st.GetApp("a")
  if a.Digest!=b.Digest||model.Digest(before)!=model.Digest(after)||h.calls.Load()!=0{t.Fatal("plan nondeterministic or not read-only")}
  events,err:=h.st.(configStore).ConfigHistory("a");if err!=nil||len(events)!=0{t.Fatal("plan persisted an audit mutation")}
  if len(a.BeforeAllow)!=4||len(a.AfterRules)!=3||len(a.ConnectorLocks)!=2{t.Fatal("plan does not disclose policy replacement")}
 }
}
func TestF11T03StaleAndConcurrentApply(t *testing.T){
 for _,sqlite:=range []bool{false,true}{
  h:=f05Setup(t,sqlite);payload:=f11Request();old:=f11Plan(t,h,payload);stale:=f11ApplyRequest(payload,old)
  if w:=h.call("/v1/apps/a/deny/repo.github.search_code","{}","admin");w.Code!=200{t.Fatal("policy mutation failed")}
  if w:=f11Call(h,"/v1/config/apply",stale,"admin");w.Code!=409{t.Fatal("stale plan applied")}
  fresh:=f11Plan(t,h,payload);apply:=f11ApplyRequest(payload,fresh)
  var wg sync.WaitGroup;var wins atomic.Int32
  for i:=0;i<12;i++{wg.Add(1);go func(){defer wg.Done();w:=f11Call(h,"/v1/config/apply",apply,"admin");if w.Code==200{wins.Add(1)}else if w.Code!=409{t.Errorf("unexpected apply status %d",w.Code)}}()}
  wg.Wait();if wins.Load()!=1||h.calls.Load()!=0{t.Fatal("CAS admitted multiple applies or dispatched")}
  app,_:=h.st.GetApp("a");events,err:=h.st.(configStore).ConfigHistory("a");if err!=nil||len(events)!=1||events[0].Revision!=app.PolicyRevision||events[0].PlanDigest!=fresh.Digest||app.PolicyRevision!=fresh.BaseRevision+1{t.Fatal("audit evidence missing or revision wrong")}
 }
}
func TestF11T04NoSelfGrantOrImplicitApply(t *testing.T){
 h:=f05Setup(t,true);payload:=f11Request();plan:=f11Plan(t,h,payload);apply:=f11ApplyRequest(payload,plan)
 before,_:=h.st.GetApp("a")
 for _,path:=range []string{"/v1/config/validate","/v1/config/plan","/v1/config/apply"}{for _,role:=range []string{"app","overlap",""}{if w:=f11Call(h,path,apply,role);w.Code!=401{t.Fatal("untrusted caller used config API")}}}
 if w:=f11Call(h,"/v1/config/apply",payload,"admin");w.Code!=400{t.Fatal("missing confirmation accepted")}
 bad:=f11Request();bad["bindings"]=map[string]string{"gh":"slack:work"};if w:=f11Call(h,"/v1/config/plan",bad,"admin");w.Code!=400{t.Fatal("mismatched binding accepted")}
 after,_:=h.st.GetApp("a");if model.Digest(before)!=model.Digest(after)||h.calls.Load()!=0{t.Fatal("unauthorized change or dispatch")}
}
func TestF11T05ExportRebindAndReproducePolicy(t *testing.T){
 h:=f05Setup(t,true);payload:=f11Request();plan:=f11Plan(t,h,payload)
 if w:=f11Call(h,"/v1/config/apply",f11ApplyRequest(payload,plan),"admin");w.Code!=200{t.Fatal("apply failed")}
 first,_:=h.st.GetApp("a")
 req:=httptest.NewRequest("GET","/v1/config/export?app=a",nil);req.Header.Set("X-PUL-Admin-Token","fixture-operator");w:=httptest.NewRecorder();h.s.Handler().ServeHTTP(w,req)
 if w.Code!=200{t.Fatalf("export failed %d",w.Code)}
 yaml:=w.Body.String()
 for _,secret:=range []string{"fixture-provider","fixture-app","fixture-account","tokenHash","credentialRef","github:work"}{if strings.Contains(yaml,secret){t.Fatal("export leaked local identity/credential")}}
 parsed,err:=project.Parse([]byte(yaml));if err!=nil||len(parsed.Connections)!=1{t.Fatal("export not portable")}
 // Separate clean fixture runtime, different named binding. Both accounts
 // are synthetic; no live provider calls are claimed.
 other:=f05Setup(t,false);rows,err:=other.broker.List();if err!=nil{t.Fatal(err)}
 for _,row:=range rows{if row.Provider=="github"{row.ID="github:replacement";if _,err:=other.broker.Create(req.Context(),row,"fixture-other");err!=nil{t.Fatal(err)}}}
 bindings:=map[string]string{};for alias:=range parsed.Connections{bindings[alias]="github:replacement"}
 imported:=map[string]any{"yaml":yaml,"app":"a","profile":"agent","bindings":bindings}
 secondPlan:=f11Plan(t,other,imported)
 if w:=f11Call(other,"/v1/config/apply",f11ApplyRequest(imported,secondPlan),"admin");w.Code!=200{t.Fatal("import apply failed")}
 second,_:=other.st.GetApp("a")
 for _,tc:=range []struct{op string;input map[string]any;allowed,approval bool}{
  {"repo.github.search_code",map[string]any{"query":"fixture"},true,false},
  {"repo.github.create_issue",map[string]any{"owner":"example","repo":"project","title":"fixture"},true,true},
  {"repo.github.create_issue",map[string]any{"owner":"example","repo":"other","title":"fixture"},false,false},
  {"repo.github.comment_issue",map[string]any{"owner":"example","repo":"project","issue_number":"1","body":"fixture"},false,false},
 }{
  op,_:=findOp(h.s.reg.Operations(),tc.op)
  for _,entry:=range []struct{app model.App;conn string}{{first,"github:work"},{second,"github:replacement"}}{
   dec:=policy.EvaluateRequest(entry.app,op,model.ExecutionRequest{Connection:entry.conn,Input:tc.input},h.s.reg.Operations())
   if (dec.Decision=="allow")!=tc.allowed||dec.ApprovalRequired!=tc.approval{t.Fatal("portable policy changed")}
  }
 }
 if h.calls.Load()!=0||other.calls.Load()!=0{t.Fatal("config operation contacted provider")}
}
