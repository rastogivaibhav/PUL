package fixtures
import("encoding/json";"strings";"testing";"github.com/vaibhav/pul/internal/connector";"github.com/vaibhav/pul/internal/model")
func TestF13FixtureStrictSchema(t *testing.T){
 op:=connector.Describe(model.Operation{Name:"repo.github.search_code",Provider:"github",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone})
 in:=map[string]any{"query":"fixture"};count:=1
 row:=Fixture{Version:1,App:"a",Namespace:"suite",Operation:op.Name,ConnectorVersion:model.Digest(op),RequestDigest:Key(op,"suite",in),Input:in,Response:Response{Count:&count,IDs:[]string{"fixture-one"}},Status:"success",Source:"synthetic",Sanitized:true}
 raw,_:=json.Marshal([]Fixture{row});if _,err:=Parse(raw,[]model.Operation{op});err!=nil{t.Fatal(err)}
 for _,change:=range []func(*Fixture){func(f *Fixture){f.Source="recorded"},func(f *Fixture){f.Sanitized=false},func(f *Fixture){f.ConnectorVersion="bad"},func(f *Fixture){f.RequestDigest="bad"},func(f *Fixture){f.Response.IDs=[]string{"provider-token"}},func(f *Fixture){f.Status="failure"},func(f *Fixture){f.Namespace="../secret"}}{bad:=row;change(&bad);b,_:=json.Marshal([]Fixture{bad});if _,err:=Parse(b,[]model.Operation{op});err==nil{t.Fatal("invalid fixture accepted")}}
 for _,b:=range []string{strings.Replace(string(raw),`"version":1`,`"version":1,"version":1`,1),strings.Replace(string(raw),`"version":1`,`"version":1,"token":"secret"`,1),string(raw)+" {}"}{if _,err:=Parse([]byte(b),[]model.Operation{op});err==nil{t.Fatal("ambiguous fixture accepted")}}
}
