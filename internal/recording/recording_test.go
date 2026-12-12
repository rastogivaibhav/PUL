package recording

import (
 "encoding/json"
 "strings"
 "testing"
 "github.com/vaibhav/pul/internal/model"
)

func TestF17ProjectionAndDrift(t *testing.T){
 op:=model.Operation{Name:"example.read",ExecutionMode:"native",Version:"v1"}
 o,err:=Project(op,"success",map[string]any{"count":2,"token":"secret-canary","nested":map[string]any{"email":"private-canary"},"ids":[]string{"private-id"}})
 if err!=nil||o.Count==nil||*o.Count!=2{t.Fatal("projection failed")}
 raw,err:=json.Marshal(o);if err!=nil{t.Fatal(err)}
 for _,v:=range []string{"secret-canary","private-canary","private-id","token","nested"}{if strings.Contains(string(raw),v){t.Fatal("raw data leaked")}}
 if CheckContract(o,op)!=nil{t.Fatal("unchanged contract rejected")}
 op.Version="v2";if CheckContract(o,op)!=ErrDrift{t.Fatal("drift not detected")}
}

func TestF17FailureClassification(t *testing.T){
 op:=model.Operation{Name:"example.read",ExecutionMode:"native"}
 for _,kind:=range []string{"timeout","rate_limited","provider_error"}{
  o,err:=Project(op,kind,nil);if err!=nil||o.Outcome!=kind||o.Count!=nil{t.Fatal("failure projection invalid")}
 }
 for _,value:=range []any{-1,1000001,1.5,"123"}{if _,err:=Project(op,"success",map[string]any{"count":value});err==nil{t.Fatal("invalid count accepted")}}
 if _,err:=Project(op,"timeout",map[string]any{"raw":"error"});err==nil{t.Fatal("raw failure accepted")}
 if _,err:=Project(op,"unknown",nil);err==nil{t.Fatal("unknown outcome accepted")}
}
