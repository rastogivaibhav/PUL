package project
import(
 "strings"
 "testing"
 "time"
 "github.com/vaibhav/pul/connectors/github"
 "github.com/vaibhav/pul/connectors/slack"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/policy"
)
const validYAML=`version: 1
project: checkout
connections: {gh: 'github:work'}
profiles:
  agent:
    allow: [{operation: repo.github.search_code, connection: gh}]
    approval: [{operation: repo.github.create_issue, connection: gh, resources: {repository: example/project}}]
    deny: [{operation: repo.github.create_issue, connection: gh, resources: {repository: example/other}}]
`
func f11Ops()[]model.Operation{return connector.NewRegistry(github.New(),slack.New()).Operations()}
func TestF11T01StrictYAMLAndPolicyValidation(t *testing.T){
 p,err:=Parse([]byte(validYAML));if err!=nil||Validate(p,f11Ops())!=nil{t.Fatal("valid project rejected")}
 for _,bad:=range []string{
  strings.Replace(validYAML,"version: 1","version: 2",1),
  strings.Replace(validYAML,"version: 1","version: '1'",1),
  validYAML+"secret: fixture\n", validYAML+"---\n{}\n",
  strings.Replace(validYAML,"project: checkout","project: checkout\nproject: other",1),
  strings.Replace(validYAML,"project: checkout","Project: checkout",1),
  strings.Replace(validYAML,"project: checkout","project: &anchor checkout",1),
  strings.Replace(validYAML,"project: checkout","project: !!str checkout",1),
  strings.Replace(validYAML,"gh: 'github:work'","gh: 'github:work', gh: 'github:other'",1),
  strings.Replace(validYAML,"connection: gh","connection: missing",1),
  strings.Replace(validYAML,"connection: gh","connection: gh, token: fixture",1),
  strings.Replace(validYAML,"allow:","unknown:",1),
  strings.Replace(validYAML,"repo.github.search_code","repo.github.not_real",1),
  strings.Replace(validYAML,"repo.github.search_code","chat.slack.auth_test",1),
  strings.Replace(validYAML,"example/project","example/*",1),
  strings.Repeat("x",MaxBytes+1),
 }{p,err:=Parse([]byte(bad));if err==nil&&Validate(p,f11Ops())==nil{t.Fatal("invalid project accepted")}}
}
func TestF11T01ExplicitBindingAndVersionLock(t *testing.T){
 p,_:=Parse([]byte(validYAML));ops:=f11Ops()
 app:=model.App{ID:"a",Status:"active",Environment:"local",PolicyRevision:1}
 c:=connections.Connection{ID:"github:work",Provider:"github",AppID:"a",Environment:"local",Status:"active",Version:1,Operations:[]string{"repo.github.search_code","repo.github.create_issue"}}
 bind:=map[string]string{"gh":"github:work"}
 plan,err:=MakePlan(p,app,"agent",bind,ops,[]connections.Connection{c},time.Now());if err!=nil{t.Fatal(err)}
 if len(plan.AfterRules)!=3||len(plan.ConnectorLocks)!=2||plan.Digest==""{t.Fatal("incomplete plan")}
 for _,mutate:=range []func(*connections.Connection){func(c *connections.Connection){c.AppID="b"},func(c *connections.Connection){c.Environment="production"},func(c *connections.Connection){c.Status="revoked"},func(c *connections.Connection){past:=time.Now().Add(-time.Minute);c.ExpiresAt=&past},func(c *connections.Connection){c.Operations=[]string{"repo.github.search_code"}}}{
  bad:=c;mutate(&bad);if _,err:=MakePlan(p,app,"agent",bind,ops,[]connections.Connection{bad},time.Now());err==nil{t.Fatal("invalid binding accepted")}
 }
 if _,err:=MakePlan(p,app,"agent",nil,ops,[]connections.Connection{c},time.Now());err==nil{t.Fatal("implicit alias binding accepted")}
 changed:=app;changed.Environment="production";if _,err:=MakePlan(p,changed,"agent",bind,ops,[]connections.Connection{c},time.Now());err==nil{t.Fatal("production profile accepted")}
 c.Version++;other,err:=MakePlan(p,app,"agent",bind,ops,[]connections.Connection{c},time.Now());if err!=nil||other.Digest==plan.Digest{t.Fatal("rotation did not invalidate plan")}
 next,_,err:=model.ConfigTransition(app,model.ConfigChange{AppID:app.ID,ExpectedRevision:app.PolicyRevision,ExpectedStateDigest:model.Digest(app),Project:plan.Project,Profile:plan.Profile,PlanDigest:plan.Digest,Rules:plan.AfterRules,Locks:plan.ConnectorLocks});if err!=nil{t.Fatal(err)}
 for _,op:=range ops{if op.Name=="repo.github.search_code"{req:=model.ExecutionRequest{Connection:"github:work",Input:map[string]any{"query":"fixture"}};if policy.EvaluateRequest(next,op,req,ops).Decision!="allow"{t.Fatal("valid lock denied")};op.Version="different";if policy.EvaluateRequest(next,op,req,ops).Decision!="deny"{t.Fatal("stale descriptor allowed")}}}
}
