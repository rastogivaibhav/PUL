package policy
import(
 "testing"
 "github.com/vaibhav/pul/internal/model"
)
func TestF20ReviewedExactPathScope(t *testing.T){
 op:=model.Operation{Name:"api.fixture.getitem",Provider:"fixture",Risk:model.RiskRead,ApprovalDefault:model.ApprovalRequired,ReviewDigest:model.Digest("fixture"),ExecutionMode:"native",Version:"legacy-v1",InputSchema:map[string]any{"type":"object","properties":map[string]any{"path":map[string]any{"type":"object","properties":map[string]any{"id":map[string]any{"type":"string"}},"required":[]string{"id"},"additionalProperties":false}},"required":[]string{"path"},"additionalProperties":false}}
 a:=model.App{ID:"a",Status:"active",Environment:"local",PolicyRules:[]model.PolicyRule{{Effect:"allow",Operation:op.Name,Connection:"fixture:work",Resources:map[string]string{"path.id":"allowed"}}}}
 for _,id:=range []string{"allowed","other","../allowed","%61llowed"}{
  req:=model.ExecutionRequest{Connection:"fixture:work",Input:map[string]any{"path":map[string]any{"id":id}}}
  d:=EvaluateRequest(a,op,req,[]model.Operation{op})
  if id=="allowed"{if d.Decision!="allow"||!d.ApprovalRequired{t.Fatal("authorized path rejected")}}else if d.Decision!="deny"{t.Fatal("foreign resource allowed")}
 }
 a.PolicyRules[0].Resources=map[string]string{"path.unknown":"allowed"};if ValidateRules(a.PolicyRules,[]model.Operation{op})==nil{t.Fatal("unknown resource accepted")}
}
