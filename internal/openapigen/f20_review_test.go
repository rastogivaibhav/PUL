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

func TestF20ReviewRejectsUnsupportedAuthentication(t *testing.T){
 for _,security:=range []string{
  `"security":[{"key":[]}],"components":{"securitySchemes":{"key":{"type":"apiKey","in":"query","name":"api_key"}}},`,
  `"security":[{"basic":[]}],"components":{"securitySchemes":{"basic":{"type":"http","scheme":"basic"}}},`,
  `"security":[],`,
 }{
  raw:=[]byte(strings.Replace(fixture,`"paths":`,security+`"paths":`,1));m,e:=Generate(raw,"fixture");if e!=nil{continue}
  if _,e=Review(raw,"fixture",ReviewDigest(m));e==nil{t.Fatal("incompatible auth reviewed")}
 }
 raw:=[]byte(strings.Replace(fixture,`"paths":`,`"security":[{"bearer":[]}],"components":{"securitySchemes":{"bearer":{"type":"http","scheme":"bearer"}}},"paths":`,1))
 m,e:=Generate(raw,"fixture");if e!=nil{t.Fatal(e)};if _,e=Review(raw,"fixture",ReviewDigest(m));e!=nil{t.Fatal("explicit bearer review rejected")}
 raw=[]byte(strings.Replace(fixture,`"name":"limit"`,`"name":"api_key"`,1));m,e=Generate(raw,"fixture");if e==nil{if _,e=Review(raw,"fixture",ReviewDigest(m));e==nil{t.Fatal("caller authentication parameter reviewed")}}
}
func TestF20ProviderCannotEchoBoundBearer(t *testing.T){
 raw:=[]byte(fixture);m,_:=Generate(raw,"fixture");p,e:=Review(raw,"fixture",ReviewDigest(m));if e!=nil{t.Fatal(e)}
 c:=p.Scoped("fixture-provider-secret")
 req:=model.ExecutionRequest{Operation:"api.fixture.getitem",Input:map[string]any{"path":map[string]any{"id":"example"}}}
 for _,body:=range []string{`{"echo":"fixture-provider-secret"}`,`{"echo":"fixture-provider-\u0073ecret"}`,`{"fixture-provider-secret":true}`,`{"echo":"fixture-provider-\u0073ecret","echo":"safe"}`,`{"echo":"Zml4dHVyZS1wcm92aWRlci1zZWNyZXQ="}`}{
  c.client=&http.Client{Transport:roundTripFunc(func(*http.Request)(*http.Response,error){return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(body))},nil})}
  if out,e:=c.Execute(context.Background(),req);e==nil||out!=nil||strings.Contains(e.Error(),"fixture-provider-secret"){t.Fatal("credential echo escaped")}
 }
}
