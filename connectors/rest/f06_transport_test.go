package rest
import("context";"errors";"io";"net/http";"strings";"sync/atomic";"testing";"github.com/vaibhav/pul/internal/model")
type rt func(*http.Request)(*http.Response,error)
func(f rt)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestF06T03RESTHeadersAndOversize(t *testing.T){
 t.Setenv("PUL_REST_ALLOWLIST","api.example.com");t.Setenv("PUL_CONNECTOR_REST_BEARER_TOKEN","fixture-global-secret")
 var calls atomic.Int32;r:=New();r.client=&http.Client{Transport:rt(func(req *http.Request)(*http.Response,error){
  calls.Add(1);if req.Header.Get("Authorization")!=""{t.Error("global credential attached")}
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(strings.Repeat("x",65537))),Header:make(http.Header)},nil
 })}
 req:=model.ExecutionRequest{Operation:"api.rest.get",Input:map[string]any{"url":"https://api.example.com","headers":map[string]any{"Authorization":"fixture"}}}
 if _,err:=r.Execute(context.Background(),req);err==nil||calls.Load()!=0{t.Fatal("header injection dispatched")}
 delete(req.Input,"headers")
 if _,err:=r.Execute(context.Background(),req);err==nil||calls.Load()!=1{t.Fatal("oversized response accepted")}
}
func TestF06T05WriteTimeoutNeverRetries(t *testing.T){
 t.Setenv("PUL_REST_ALLOWLIST","api.example.com");var calls atomic.Int32;r:=New()
 r.client=&http.Client{Transport:rt(func(*http.Request)(*http.Response,error){calls.Add(1);return nil,context.DeadlineExceeded})}
 _,err:=r.Execute(context.Background(),model.ExecutionRequest{Operation:"api.rest.post",Input:map[string]any{"url":"https://api.example.com","body":map[string]any{"fixture":true}}})
 if err==nil||errors.Is(err,nil)||calls.Load()!=1{t.Fatalf("unsafe retry: %d",calls.Load())}
}
