package policy

import (
	"github.com/vaibhav/pul/internal/model"
	"slices"
)

func Evaluate(app model.App, op model.Operation) model.PolicyDecision {
	if app.Status != "active" {
		return model.PolicyDecision{Decision: "deny", Reason: "app inactive"}
	}
	if slices.Contains(app.DeniedOperations, op.Name) {
		return model.PolicyDecision{Decision: "deny", Reason: "operation explicitly denied"}
	}
	if !slices.Contains(app.AllowedOperations, op.Name) {
		return model.PolicyDecision{Decision: "deny", Reason: "operation not allowed for app"}
	}
	if op.Risk == model.RiskDestructive || op.Risk == model.RiskAdmin || op.ApprovalDefault == model.ApprovalAlways || op.ApprovalDefault == model.ApprovalRequired || slices.Contains(app.ApprovalRequired, op.Name) {
		return model.PolicyDecision{Decision: "allow", Reason: "approval required by risk or policy", ApprovalRequired: true}
	}
	return model.PolicyDecision{Decision: "allow", Reason: "allowed", ApprovalRequired: false}
}
