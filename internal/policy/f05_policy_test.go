package policy
import("testing";"github.com/vaibhav/pul/internal/model")
func TestF05ProductionWriteAndApprovalOnlyGrant(t *testing.T){
 op:=model.Operation{Name:"test.write",Provider:"test",Risk:model.RiskWrite,ApprovalDefault:model.ApprovalNone}
 app:=model.App{ID:"a",Status:"active",Environment:"production",AllowedOperations:[]string{op.Name}}
 if d:=EvaluateRequest(app,op,model.ExecutionRequest{},[]model.Operation{op});d.Decision!="allow"||!d.ApprovalRequired{t.Fatal("production write not held")}
 app.Environment="local";app.AllowedOperations=nil;app.PolicyRules=[]model.PolicyRule{{Effect:"approval",Operation:op.Name}}
 if d:=EvaluateRequest(app,op,model.ExecutionRequest{},[]model.Operation{op});d.Decision!="allow"||!d.ApprovalRequired{t.Fatal("approval-only rule is not explicit conditional grant")}
 app.DeniedOperations=[]string{op.Name}
 if d:=EvaluateRequest(app,op,model.ExecutionRequest{},[]model.Operation{op});d.Decision!="deny"{t.Fatal("deny precedence failed")}
}
