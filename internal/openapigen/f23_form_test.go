package openapigen

import (
 "context"
 "io"
 "net/http"
 "strings"
 "testing"

 "github.com/vaibhav/pul/internal/model"
)

func TestF20F23FormEncoding(t *testing.T){
 raw:=[]byte(strings.Replace(fixture,"application/json","application/x-www-form-urlencoded",1))
 m,e:=Generate(raw,"fixture");if e!=nil{t.Fatal(e)}
 var op string
 for _,s:=range m.Operations{if s.Rest.Method=="POST"{op=s.Operation.Name;if s.Rest.ContentType!="application/x-www-form-urlencoded"||s.Operation.ExecutionMode!="catalog_only"{t.Fatal("form contract not bound")}}}
 p,e:=Review(raw,"fixture",ReviewDigest(m));if e!=nil{t.Fatal(e)}
 c:=p.Scoped("fixture-provider-secret");calls:=0
 c.client=&http.Client{Transport:roundTripFunc(func(r *http.Request)(*http.Response,error){
  calls++;body,_:=io.ReadAll(r.Body)
  if string(body)!="name=a%26b%3Dc+%2B"||r.Header.Get("Content-Type")!="application/x-www-form-urlencoded"||r.Header.Get("Authorization")!="Bearer fixture-provider-secret"||r.URL.Host!="api.example.com"{t.Fatal("form transport changed contract")}
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader("{}"))},nil
 })}
 for _,body:=range []map[string]any{{"name":[]any{"x"}},{"name":"x","extra":"y"},{"name":"x\n"}}{
  if _,e:=c.Execute(context.Background(),model.ExecutionRequest{Operation:op,Input:map[string]any{"body":body}});e==nil{t.Fatal("invalid body dispatched")}
 }
 if calls!=0{t.Fatal("unexpected dispatch")}
 if _,e:=c.Execute(context.Background(),model.ExecutionRequest{Operation:op,Input:map[string]any{"body":map[string]any{"name":"a&b=c +"}}});e!=nil||calls!=1{t.Fatal("valid form rejected",e)}
 nested:=strings.Replace(string(raw),`"name":{"type":"string"}`,`"name":{"type":"array","items":{"type":"string"}}`,1)
 if _,e:=Generate([]byte(nested),"fixture");e==nil{t.Fatal("unsupported nested form accepted")}
 encoding:=strings.Replace(string(raw),`"application/x-www-form-urlencoded":{"schema"`,`"application/x-www-form-urlencoded":{"encoding":{"name":{"style":"deepObject"}},"schema"`,1)
 if _,e:=Generate([]byte(encoding),"fixture");e==nil{t.Fatal("unsupported encoding accepted")}
}
