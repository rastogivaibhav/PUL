package servicenow

import (
	"context"
	"testing"

	"github.com/vaibhav/pul/internal/model"
)

func TestServiceNowDryRunWithoutCredentials(t *testing.T) {
	out, err := New().Execute(context.Background(), model.ExecutionRequest{Operation: "ticket.servicenow.create", Input: map[string]any{"short_description": "test"}})
	if err != nil {
		t.Fatal(err)
	}
	if out["mode"] != "dry_run" {
		t.Fatalf("expected dry_run, got %#v", out)
	}
}
