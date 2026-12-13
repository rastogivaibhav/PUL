package openapigen

import (
 "context"
 "io"
 "net/http"
 "strings"
 "testing"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
)
type roundTripFunc func(*http.Request)(*http.Response,error)
func(f roundTripFunc)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestF20ReviewedPackTransport(t *testing.T){
 raw:=[]byte(fixture);m,e:=Generate(raw,"fixture");if e!=nil{t.Fatal(e)}
 digest:=ReviewDigest(m)
 if _,e=Review(raw,"fixture","sha256:wrong");e==nil{t.Fatal("unpinned review")}
 if _,e=Review([]byte(fixture+" "),"fixture",digest);e==nil{t.Fatal("changed source accepted")}
 p,e:=Review(raw,"fixture",digest);if e!=nil{t.Fatal(e)}
 c:=p.Scoped("fixture-provider-secret");calls:=0
 c.client=&http.Client{Transport:roundTripFunc(func(r *http.Request)(*http.Response,error){
  calls++
  if r.URL.String()!="https://api.example.com/v1/items/item-1?limit=2"||r.Method!="GET"||r.Header.Get("Authorization")!="Bearer fixture-provider-secret"{t.Error("incorrect bound request")}
  return &http.Response{StatusCode:200,Header:http.Header{"Content-Type":[]string{"application/json"}},Body:io.NopCloser(strings.NewReader("{}"))},nil
 })}
 op:=model.Operation{};for _,x:=range c.Operations(){if x.Name=="api.fixture.getitem"{op=x}}
 if op.ExecutionMode!="native"||op.ReviewDigest!=digest||op.ApprovalDefault!=model.ApprovalRequired{t.Fatal("review contract missing")}
 req:=model.ExecutionRequest{Operation:op.Name,Input:map[string]any{"path":map[string]any{"id":"item-1"},"query":map[string]any{"limit":float64(2)}}}
 if e=connector.ValidateInput(op,req.Input);e!=nil{t.Fatal(e)}
 if _,e=c.Execute(context.Background(),req);e!=nil{t.Fatal(e)}
 for _,bad:=range []string{"..","a/b","%2e%2e","a?x=1","a\\b","https://other.example.com"}{
  req.Input["path"]=map[string]any{"id":bad};if _,e=c.Execute(context.Background(),req);e==nil{t.Fatal("unsafe path dispatched")}
 }
 req.Input["path"]=map[string]any{"id":"item-1"};req.Input["headers"]=map[string]any{"Authorization":"bad"}
 if _,e=c.Execute(context.Background(),req);e==nil||calls!=1{t.Fatal("header injection or invalid dispatch")}
 if _,e=p.Scoped("").Execute(context.Background(),model.ExecutionRequest{Operation:op.Name});e==nil{t.Fatal("unbound connector executable")}
}
