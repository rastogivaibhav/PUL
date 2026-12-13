package openapigen
import(
 "encoding/json"
 "fmt"
 "sort"
 "strings"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/fixtures"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/pack"
)
// Scaffold is a disposable illustrative spec, not an installed connector.
const Scaffold=`{
  "openapi":"3.0.3",
  "info":{"title":"Example API","version":"1"},
  "servers":[{"url":"https://api.example.com"}],
  "paths":{"/items/{id}":{"get":{"operationId":"getItem",
    "parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}],
    "responses":{"200":{"description":"Example JSON response"}}
  }}}
}
`
type ChangeReport struct{
 Before string `json:"beforeReviewDigest"`
 After string `json:"afterReviewDigest"`
 Added []string `json:"added"`
 Removed []string `json:"removed"`
 Changed []string `json:"changed"`
 Breaking bool `json:"breaking"`
 ReviewRequired bool `json:"reviewRequired"`
}
// Conservative: any existing contract change is potentially breaking. A
// source-only change still invalidates review, even if no contract changes.
func Compare(before,after pack.Manifest)ChangeReport{
 out:=ChangeReport{Before:ReviewDigest(before),After:ReviewDigest(after),Added:[]string{},Removed:[]string{},Changed:[]string{}}
 a,b:=map[string]string{},map[string]string{}
 for _,op:=range before.Operations{a[op.Operation.Name]=model.Digest(op)}
 for _,op:=range after.Operations{b[op.Operation.Name]=model.Digest(op)}
 for name,digest:=range a{next,ok:=b[name];if !ok{out.Removed=append(out.Removed,name)}else if next!=digest{out.Changed=append(out.Changed,name)}}
 for name:=range b{if _,ok:=a[name];!ok{out.Added=append(out.Added,name)}}
 sort.Strings(out.Added);sort.Strings(out.Removed);sort.Strings(out.Changed)
 out.Breaking=len(out.Removed)>0||len(out.Changed)>0||before.Provider!=after.Provider
 out.ReviewRequired=out.Before!=out.After;return out
}
func ContributorDocs(p *Reviewed)(string,error){
 if p==nil{return "",reviewError}
 var b strings.Builder
 fmt.Fprintf(&b,"# %s reviewed connector\n\nReview digest: `%s`\n\nAll operations require operator approval and a destination-bound named bearer connection. Examples are synthetic, not authorisation or verified provider results.\n",p.provider,p.digest)
 for _,op:=range p.Operations(){
  example,ok:=connector.ReviewedExample(op);if !ok{return "",reviewError}
  raw,e:=json.MarshalIndent(example,"","  ");if e!=nil{return "",e}
  schema,e:=json.MarshalIndent(op.InputSchema,"","  ");if e!=nil{return "",e}
  fmt.Fprintf(&b,"\n## %s\n\nRisk: %s; approval required.\n\nInput example:\n\n```json\n%s\n```\n\nInput contract:\n\n```json\n%s\n```\n",op.Name,op.Risk,raw,schema)
  if b.Len()>MaxInput{return "",reviewError}
 }
 return b.String(),nil
}
func SyntheticFixtures(p *Reviewed,app,namespace string)([]fixtures.Fixture,error){
 if p==nil||!fixtures.ValidNamespace(app)||!fixtures.ValidNamespace(namespace)||namespace=="recorded"{return nil,reviewError}
 ops:=p.Operations();rows:=[]fixtures.Fixture{}
 for _,op:=range ops{
  input,ok:=connector.ReviewedExample(op);if !ok{return nil,reviewError}
  count:=1
  rows=append(rows,fixtures.Fixture{Version:1,App:app,Namespace:namespace,Operation:op.Name,ConnectorVersion:model.Digest(op),RequestDigest:fixtures.Key(op,namespace,input),Input:input,Response:fixtures.Response{Count:&count,IDs:[]string{"fixture-example"}},Status:"success",Source:"synthetic",Sanitized:true})
 }
 raw,e:=json.Marshal(rows);if e!=nil{return nil,e};if _,e=fixtures.Parse(raw,ops);e!=nil{return nil,e};return rows,nil
}
