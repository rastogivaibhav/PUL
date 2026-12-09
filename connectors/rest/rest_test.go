package rest

import (
	"context"
	"testing"

	"github.com/vaibhav/pul/internal/model"
)

func TestRESTRequiresAllowlist(t *testing.T) {
	t.Setenv("PUL_REST_ALLOWLIST", "")
	_, err := New().Execute(context.Background(), model.ExecutionRequest{Operation: "api.rest.get", Input: map[string]any{"url": "https://example.com"}})
	if err == nil {
		t.Fatal("expected allowlist error")
	}
}

func TestRESTRejectsHttpByDefault(t *testing.T) {
	t.Setenv("PUL_REST_ALLOWLIST", "example.com")
	_, err := New().Execute(context.Background(), model.ExecutionRequest{Operation: "api.rest.get", Input: map[string]any{"url": "http://example.com"}})
	if err == nil {
		t.Fatal("expected http rejection")
	}
}
