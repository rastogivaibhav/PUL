package jira
import("context";"io";"net/http";"strings";"testing";"github.com/vaibhav/pul/internal/model")
type f08RT func(*http.Request)(*http.Response,error)
func(f f08RT)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestF08JiraEnhancedSearchAndTransition(t *testing.T){
 j:=New();j.baseURL="https://fixture.atlassian.net";j.email="fixture@example.invalid";j.token="fixture-token"
 j.client=&http.Client{Transport:f08RT(func(r *http.Request)(*http.Response,error){
  if r.Method=="GET"{if r.URL.Path!="/rest/api/3/search/jql"{t.Error("obsolete Jira search endpoint")};return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(`{"issues":[],"isLast":true}`)),Header:make(http.Header)},nil}
  return &http.Response{StatusCode:204,Body:io.NopCloser(strings.NewReader("")),Header:make(http.Header)},nil
 })}
 if _,err:=j.Execute(context.Background(),model.ExecutionRequest{Mode:"live",Operation:"ticket.jira.search",Input:map[string]any{"jql":"project = FIX"}});err!=nil{t.Fatal(err)}
 if _,err:=j.Execute(context.Background(),model.ExecutionRequest{Mode:"live",Operation:"ticket.jira.transition",Input:map[string]any{"issueKey":"FIX-1","transitionId":"10"}});err!=nil{t.Fatal("valid empty transition response rejected")}
}
