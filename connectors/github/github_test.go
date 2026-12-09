package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vaibhav/pul/internal/model"
)

func TestGitHubCreateIssueRetriesTransientFailure(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("missing auth")
		}
		if atomic.LoadInt32(&calls) == 1 {
			http.Error(w, `{"message":"temporary"}`, 500)
			return
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"number":42,"html_url":"https://example/issues/42"}`))
	}))
	defer srv.Close()
	gh := New()
	gh.baseURL = srv.URL
	gh.token = "test-token"
	out, err := gh.Execute(context.Background(), model.ExecutionRequest{Operation: "repo.github.create_issue", Input: map[string]any{"owner": "o", "repo": "r", "title": "t"}})
	if err != nil {
		t.Fatal(err)
	}
	if out["statusCode"].(int) != 200 {
		t.Fatalf("unexpected status %#v", out)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("expected retry, got %d calls", calls)
	}
}

func TestGitHubRateLimitError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "999")
		http.Error(w, `{"message":"rate limited"}`, 403)
	}))
	defer srv.Close()
	gh := New()
	gh.baseURL = srv.URL
	gh.token = "test-token"
	_, err := gh.Execute(context.Background(), model.ExecutionRequest{Operation: "repo.github.search_code", Input: map[string]any{"query": "pul"}})
	if err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("expected rate limit error, got %v", err)
	}
}
