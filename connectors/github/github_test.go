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

func TestGitHubCreateIssueDoesNotRetryAmbiguousFailure(t *testing.T) {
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
	_, err := gh.Execute(context.Background(), model.ExecutionRequest{Operation: "repo.github.create_issue", Input: map[string]any{"owner": "o", "repo": "r", "title": "t"}})
	if err == nil { t.Fatal("ambiguous 500 must not report success") }
	if atomic.LoadInt32(&calls) != 1 { t.Fatalf("unsafe repeated write: %d", calls) }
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

func TestGitHubSafeReadRetriesTransientFailure(t *testing.T) {
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!="GET"{t.Error("not a safe read")}
  if calls.Add(1)==1{http.Error(w,"temporary",500);return}
  w.Write([]byte(`{"items":[]}`))
 }))
 defer srv.Close()
 gh:=New();gh.baseURL=srv.URL;gh.token="fixture"
 if _,err:=gh.Execute(context.Background(),model.ExecutionRequest{Operation:"repo.github.search_code",Input:map[string]any{"query":"fixture"}});err!=nil{t.Fatal(err)}
 if calls.Load()!=2{t.Fatalf("safe reads=%d",calls.Load())}
}
