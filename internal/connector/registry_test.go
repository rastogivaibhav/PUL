package connector

import (
	"context"
	"testing"

	"github.com/vaibhav/pul/internal/model"
)

type testConnector struct {
	provider string
	ops      []model.Operation
	marker   string
}

func (c testConnector) Provider() string              { return c.provider }
func (c testConnector) Operations() []model.Operation { return c.ops }
func (c testConnector) Execute(context.Context, model.ExecutionRequest) (map[string]any, error) {
	return map[string]any{"marker": c.marker}, nil
}
func (c testConnector) Health(context.Context) error { return nil }

func TestRegisterPreservesNativeConnectorAndAddsNonConflictingPackOperations(t *testing.T) {
	native := testConnector{provider: "gmail", marker: "native", ops: []model.Operation{{Name: "email.gmail.search", Provider: "gmail"}}}
	pack := testConnector{provider: "gmail", marker: "pack", ops: []model.Operation{{Name: "email.gmail.search", Provider: "gmail"}, {Name: "email.gmail.archive", Provider: "gmail"}}}
	r := NewRegistry(native)
	r.Register(pack)

	provider, _ := r.Connector("gmail")
	out, _ := provider.Execute(context.Background(), model.ExecutionRequest{})
	if out["marker"] != "native" {
		t.Fatalf("native provider was replaced: %#v", out)
	}

	search, _ := r.ConnectorForOperation("email.gmail.search")
	searchOut, _ := search.Execute(context.Background(), model.ExecutionRequest{})
	if searchOut["marker"] != "native" {
		t.Fatalf("native operation was replaced: %#v", searchOut)
	}

	archive, ok := r.ConnectorForOperation("email.gmail.archive")
	if !ok {
		t.Fatal("pack-only operation was not registered")
	}
	archiveOut, _ := archive.Execute(context.Background(), model.ExecutionRequest{})
	if archiveOut["marker"] != "pack" {
		t.Fatalf("expected pack operation, got %#v", archiveOut)
	}

	if got := len(r.Operations()); got != 2 {
		t.Fatalf("expected 2 unique operations, got %d", got)
	}
}
