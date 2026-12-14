package openapigen

import(
 "context"
 "io"
 "net/http"
 "strings"
 "testing"
 "github.com/vaibhav/pul/internal/model"
)
func TestF20F23StripeExpansion(t *testing.T){
 raw:=[]byte(`{"openapi":"3.0.3","info":{"title":"Stripe fixture","version":"1"},"servers":[{"url":"https://api.stripe.com/"}],"security":[{"bearer":[]}],"components":{"securitySchemes":{"bearer":{"type":"http","scheme":"bearer"}}},"paths":{"/v1/items/{id}":{"get":{"operationId":"getItem","parameters":[{"name":"id","in":"path","required":true,"style":"simple","schema":{"type":"string"}},{"name":"expand","in":"query","style":"deepObject","explode":true,"schema":{"type":"array","items":{"type":"string","maxLength":10}}}],"requestBody":{"required":false,"content":{"application/x-www-form-urlencoded":{"encoding":{},"schema":{"type":"object","properties":{},"additionalProperties":false}}}},"responses":{"200":{"description":"ok"}}}}}}`)
 m,e:=Generate(raw,"stripe");if e!=nil{t.Fatal(e)}
 if _,e:=Generate(raw,"other");e==nil{t.Fatal("provider-specific encoding accepted generically")}
 p,e:=Review(raw,"stripe",ReviewDigest(m));if e!=nil{t.Fatal(e)}
 c:=p.Scoped("fixture-provider-secret");calls:=0
 c.client=&http.Client{Transport:roundTripFunc(func(r *http.Request)(*http.Response,error){
  calls++;if r.URL.RawQuery!="expand%5B%5D=a%26b&expand%5B%5D=c"||r.Body!=nil{t.Fatal("incorrect Stripe request",r.URL.RawQuery)}
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader("{}"))},nil
 })}
 input:=map[string]any{"path":map[string]any{"id":"abc"},"query":map[string]any{"expand":[]any{"a&b","c"}}}
 req:=model.ExecutionRequest{Operation:"api.stripe.getitem",Input:input}
 if _,e:=c.Execute(context.Background(),req);e!=nil||calls!=1{t.Fatal("valid expansion failed",e)}
 input["body"]=map[string]any{};if _,e:=c.Execute(context.Background(),req);e==nil||calls!=1{t.Fatal("GET body permitted")};delete(input,"body")
 input["query"]=map[string]any{"expand":[]any{"too-long-value"}};if _,e:=c.Execute(context.Background(),req);e==nil||calls!=1{t.Fatal("constraint bypass")}
}
