package openapigen

import (
 "context"
 "encoding/json"
 "strings"
 "testing"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/pack"
)

const fixture=`{"openapi":"3.0.3","info":{"title":"fixture","version":"1"},"servers":[{"url":"https://api.example.com/v1"}],"paths":{"/items/{id}":{"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}],"get":{"operationId":"getItem","parameters":[{"name":"limit","in":"query","schema":{"type":"integer"}}],"responses":{"200":{"description":"ok"}}}},"/items":{"post":{"operationId":"createItem","requestBody":{"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}}}},"responses":{"201":{"description":"ok"}}}}}}`
func TestF20DeterministicCatalogueGeneration(t *testing.T){
 m,err:=Generate([]byte(fixture),"fixture");if err!=nil{t.Fatal(err)}
 if len(pack.Validate(m))!=0||len(m.Operations)!=2||m.Maturity!=pack.MaturityCatalogImported{t.Fatal("invalid generated pack")}
 a,_:=json.Marshal(m);again,err:=Generate([]byte(fixture),"fixture");b,_:=json.Marshal(again);if err!=nil||string(a)!=string(b){t.Fatal("non-deterministic output")}
 for _,op:=range m.Operations{
  if op.Operation.ExecutionMode!="catalog_only"||op.Maturity!=pack.MaturityCatalogImported||op.Rest.ServerURL!="https://api.example.com/v1"||op.Operation.ApprovalDefault!=model.ApprovalRequired{t.Fatal("unsafe generated operation")}
  if op.Operation.InputSchema==nil||op.Operation.Retry!="never"{t.Fatal("missing contract")}
  if _,err:=pack.NewConnector(m).Execute(context.Background(),model.ExecutionRequest{Operation:op.Operation.Name,Mode:"live"});err==nil{t.Fatal("unreviewed pack executable")}
 }
 if !strings.Contains(string(a),`"path"`)||!strings.Contains(string(a),`"body"`){t.Fatal("input projection missing")}
}
func TestF20RejectAmbiguousOrUnsafeSpecifications(t *testing.T){
 cases:=[]string{
  strings.Replace(fixture,`"openapi":"3.0.3"`,`"openapi":"3.0.3","openapi":"3.0.3"`,1),
  strings.Replace(fixture,"https://api.example.com/v1","http://api.example.com/v1",1),
  strings.Replace(fixture,"https://api.example.com/v1","https://127.0.0.1/v1",1),
  strings.Replace(fixture,"https://api.example.com/v1","https://user:pass@api.example.com",1),
  strings.Replace(fixture,`"operationId":"getItem"`,`"operationId":"getItem","servers":[{"url":"https://other.example.com"}]`,1),
  strings.Replace(fixture,`"type":"string"`,`"$ref":"https://example.com/schema"`,1),
  strings.Replace(fixture,`"operationId":"createItem"`,`"operationId":"getItem"`,1),
  strings.Replace(fixture,"/items/{id}","/items/../{id}",1),
  fixture+`{}`,
 }
 for i,raw:=range cases{if _,err:=Generate([]byte(raw),"fixture");err==nil{t.Errorf("unsafe fixture %d accepted",i)}}
 if _,err:=Generate([]byte(fixture),"../fixture");err==nil{t.Fatal("unsafe provider accepted")}
}
