package policy

import (
	"testing"

	"github.com/vaibhav/pul/internal/model"
)

func TestEvaluateDeniesUnknownPermission(t *testing.T) {
	app := model.App{ID: "app_acos", Status: "active"}
	op := model.Operation{Name: "ticket.jira.create", Risk: model.RiskWrite, ApprovalDefault: model.ApprovalRequired}
	dec := Evaluate(app, op)
	if dec.Decision != "deny" {
		t.Fatalf("expected deny, got %s", dec.Decision)
	}
}

func TestEvaluateRequiresApprovalForWrite(t *testing.T) {
	app := model.App{ID: "app_acos", Status: "active", AllowedOperations: []string{"ticket.jira.create"}}
	op := model.Operation{Name: "ticket.jira.create", Risk: model.RiskWrite, ApprovalDefault: model.ApprovalRequired}
	dec := Evaluate(app, op)
	if dec.Decision != "allow" || !dec.ApprovalRequired {
		t.Fatalf("expected allow with approval, got %+v", dec)
	}
}

func TestEvaluateAllowsRead(t *testing.T) {
	app := model.App{ID: "app_acos", Status: "active", AllowedOperations: []string{"email.gmail.search"}}
	op := model.Operation{Name: "email.gmail.search", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone}
	dec := Evaluate(app, op)
	if dec.Decision != "allow" || dec.ApprovalRequired {
		t.Fatalf("expected allow without approval, got %+v", dec)
	}
}
