package github

import (
	"context"
 "strings"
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
	gh.baseURL=srv.URL;gh.client=srv.Client()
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
	gh.baseURL=srv.URL;gh.client=srv.Client()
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
 gh:=New();gh.baseURL=srv.URL;gh.client=srv.Client();gh.token="fixture"
 if _,err:=gh.Execute(context.Background(),model.ExecutionRequest{Operation:"repo.github.search_code",Input:map[string]any{"query":"fixture"}});err!=nil{t.Fatal(err)}
 if calls.Load()!=2{t.Fatalf("safe reads=%d",calls.Load())}
}

func TestF04ScopedGitHubAccountsAndNoFallback(t *testing.T){
 t.Setenv("PUL_CONNECTOR_GITHUB_TOKEN","legacy-fixture")
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls.Add(1)
  switch r.Header.Get("Authorization"){
  case "Bearer alice-fixture":
   if r.URL.Path=="/user"{w.Write([]byte(`{"id":101}`));return}
   w.Write([]byte(`{"account":"alice"}`))
  case "Bearer bob-fixture":
   if r.URL.Path=="/user"{w.Write([]byte(`{"id":202}`));return}
   w.Write([]byte(`{"account":"bob"}`))
  default:t.Error("unexpected or fallback credential");w.WriteHeader(401)
  }
 }))
 defer srv.Close()
 for _,tc:=range []struct{token,id,account string}{{"alice-fixture","101","alice"},{"bob-fixture","202","bob"}}{
  g:=NewScoped(tc.token);g.baseURL=srv.URL;g.client=srv.Client()
  id,_,err:=g.VerifyIdentity(context.Background());if err!=nil||id!=tc.id{t.Fatalf("identity mismatch %s %v",id,err)}
  out,err:=g.Execute(context.Background(),model.ExecutionRequest{Operation:"repo.github.search_code",Input:map[string]any{"query":"fixture"}})
  if err!=nil||out["account"]!=tc.account{t.Fatal("scoped HTTP request crossed credentials")}
 }
 empty:=NewScoped("");empty.baseURL=srv.URL;empty.client=srv.Client()
 if _,err:=empty.Execute(context.Background(),model.ExecutionRequest{Operation:"repo.github.search_code",Input:map[string]any{"query":"fixture"}});err==nil{t.Fatal("empty scoped token fell back")}
 if calls.Load()!=4{t.Fatalf("unexpected dispatches %d",calls.Load())}
}

func TestF06T03GitHubRejectsTruncatedAndInvalidSuccess(t *testing.T){
 for _,body:=range []string{strings.Repeat("x",256*1024+1), "not-json"}{
  var calls atomic.Int32
  srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls.Add(1);w.Write([]byte(body))}))
  gh:=NewScoped("fixture");gh.baseURL=srv.URL;gh.client=srv.Client()
  _,err:=gh.Execute(context.Background(),model.ExecutionRequest{Operation:"repo.github.search_code",Input:map[string]any{"query":"fixture"}})
  srv.Close()
  if err==nil||calls.Load()!=1{t.Fatal("oversized or malformed success accepted or retried")}
 }
}
