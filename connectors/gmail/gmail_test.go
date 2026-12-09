package gmail

import (
	"context"
	"testing"

	"github.com/vaibhav/pul/internal/model"
)

func TestGmailDryRunWithoutToken(t *testing.T) {
	out, err := New().Execute(context.Background(), model.ExecutionRequest{Operation: "email.gmail.search", Input: map[string]any{"query": "test"}})
	if err != nil {
		t.Fatal(err)
	}
	if out["mode"] != "dry_run" {
		t.Fatalf("expected dry_run, got %#v", out)
	}
}
