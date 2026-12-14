package openapigen

import (
 "context"
 "encoding/json"
 "io"
 "net/http"
 "strings"
 "testing"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
)

func TestF20F23StringConstraints(t *testing.T){
 raw:=[]byte(strings.Replace(fixture,`"type":"string"`,`"type":"string","enum":["item-1","item-2","bad"],"minLength":5,"maxLength":6`,1))
 m,e:=Generate(raw,"fixture");if e!=nil{t.Fatal(e)}
 p,e:=Review(raw,"fixture",ReviewDigest(m));if e!=nil{t.Fatal(e)}
 c:=p.Scoped("fixture-provider-secret");calls:=0
 c.client=&http.Client{Transport:roundTripFunc(func(r *http.Request)(*http.Response,error){
  calls++;if r.URL.Path!="/v1/items/item-1"{t.Fatal("wrong endpoint")}
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader("{}"))},nil
 })}
 var op model.Operation
 for _,x:=range c.Operations(){if x.Name=="api.fixture.getitem"{op=x}}
 rawContract,_:=json.Marshal(op.InputSchema)
 if !strings.Contains(string(rawContract),`"enum":["item-1","item-2","bad"]`)||!strings.Contains(string(rawContract),`"minLength":5`){t.Fatal("constraint lost")}
 for _,v:=range []string{"item-3","bad","item-111","../xx"}{
  input:=map[string]any{"path":map[string]any{"id":v}}
  if _,e:=c.Execute(context.Background(),model.ExecutionRequest{Operation:op.Name,Input:input});e==nil{t.Fatal("invalid input dispatched")}
 }
 if calls!=0{t.Fatal("invalid input reached transport")}
 if _,e:=c.Execute(context.Background(),model.ExecutionRequest{Operation:op.Name,Input:map[string]any{"path":map[string]any{"id":"item-1"}}});e!=nil||calls!=1{t.Fatal("valid request rejected",e)}
 if _,ok:=connector.ReviewedExample(op);!ok{t.Fatal("no valid shape example")}
 for _,constraint:=range []string{`"enum":[]`,`"enum":["a","a"]`,`"enum":[1]`,`"minLength":1.5`,`"minLength":7,"maxLength":2`,`"maxLength":-1`,`"pattern":"unsafe"`}{
  doc:=strings.Replace(fixture,`"type":"string"`,`"type":"string",`+constraint,1)
  if _,e:=Generate([]byte(doc),"fixture");e==nil{t.Fatalf("invalid or unsupported constraint accepted: %s",constraint)}
 }
 // Length restrictions count Unicode codepoints but the existing transport
 // byte and safe-path constraints still apply.
 doc:=strings.Replace(fixture,`"name":{"type":"string"}`,`"name":{"type":"string","minLength":2,"maxLength":2}`,1)
 m,e=Generate([]byte(doc),"fixture");if e!=nil{t.Fatal(e)}
 p,e=Review([]byte(doc),"fixture",ReviewDigest(m));if e!=nil{t.Fatal(e)}
 for _,op:=range p.Operations(){if op.Name!="api.fixture.createitem"{continue};for _,v:=range []string{"éé","x","ééé"}{err:=connector.ValidateInput(op,map[string]any{"body":map[string]any{"name":v}});if (err==nil)!=(v=="éé"){t.Fatal("string length enforcement failed",v)}}}
}
