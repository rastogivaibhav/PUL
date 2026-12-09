// Package starling implements sandbox-only, read-only banking operations.
package starling

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
)

const origin = "https://api-sandbox.starlingbank.com"
var uid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
type Provider struct { secrets secret.Store; client *http.Client }
func New(s secret.Store) *Provider {
 return &Provider{secrets:s, client:&http.Client{Timeout:15*time.Second, CheckRedirect:func(*http.Request, []*http.Request) error{return http.ErrUseLastResponse}}}
}
func (*Provider) Provider() string {return "starling"}
func (*Provider) Operations() []model.Operation {
 op:=func(name,desc string, fields ...string) model.Operation{return model.Operation{Name:name, Domain:"banking", Provider:"starling", Verb:"get", Risk:model.RiskRead, ApprovalDefault:model.ApprovalNone, Description:desc, RequiredInput:fields}}
 return []model.Operation{op("banking.starling.accounts","List sandbox accounts"),op("banking.starling.balance","Read sandbox account balance","account_uid"),op("banking.starling.transactions","Read sandbox transaction feed for a bounded date range","account_uid","category_uid","from","to")}
}
func (p *Provider) token() (string,error) {
 if p.secrets==nil{return "",fmt.Errorf("Starling sandbox token not configured")}
 b,ok,err:=p.secrets.Get("connector/starling/token")
 if err!=nil||!ok||strings.TrimSpace(string(b))=="" {return "",fmt.Errorf("Starling sandbox token not configured")}
 return strings.TrimSpace(string(b)),nil
}
func (p *Provider) Health(context.Context) error {_,err:=p.token();return err}
func str(m map[string]any,k string) string {s,_:=m[k].(string);return s}
func (p *Provider) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any,error) {
 path:="/api/v2/accounts"
 allowed:=map[string]bool{}
 switch req.Operation {
 case "banking.starling.accounts":
 case "banking.starling.balance":
  allowed["account_uid"]=true
  a:=str(req.Input,"account_uid");if !uid.MatchString(a){return nil,fmt.Errorf("invalid account_uid")}
  path+="/"+a+"/balance"
 case "banking.starling.transactions":
  for _,k:=range []string{"account_uid","category_uid","from","to"}{allowed[k]=true}
  a,c:=str(req.Input,"account_uid"),str(req.Input,"category_uid")
  if !uid.MatchString(a)||!uid.MatchString(c){return nil,fmt.Errorf("invalid account or category UID")}
  f,e:=time.Parse(time.RFC3339,str(req.Input,"from"));t,e2:=time.Parse(time.RFC3339,str(req.Input,"to"))
  if e!=nil||e2!=nil||!t.After(f)||t.Sub(f)>31*24*time.Hour{return nil,fmt.Errorf("invalid date range (maximum 31 days)")}
  path="/api/v2/feed/account/"+a+"/category/"+c+"/transactions-between?"+url.Values{"minTransactionTimestamp":{f.UTC().Format(time.RFC3339)},"maxTransactionTimestamp":{t.UTC().Format(time.RFC3339)}}.Encode()
 default:return nil,fmt.Errorf("unsupported Starling operation")
 }
 for k:=range req.Input{if !allowed[k]{return nil,fmt.Errorf("unexpected Starling input field")}}
 token,err:=p.token();if err!=nil{return nil,err}
 r,err:=http.NewRequestWithContext(ctx,http.MethodGet,origin+path,nil);if err!=nil{return nil,fmt.Errorf("invalid Starling request")}
 r.Header.Set("Authorization","Bearer "+token);r.Header.Set("Accept","application/json");r.Header.Set("User-Agent","Rasvai-PUL-Sandbox/1.0")
 res,err:=p.client.Do(r);if err!=nil{return nil,fmt.Errorf("Starling sandbox transport failed")}
 defer res.Body.Close()
 if res.StatusCode!=http.StatusOK{return nil,fmt.Errorf("Starling sandbox HTTP %d",res.StatusCode)}
 const max=2<<20
 b,err:=io.ReadAll(io.LimitReader(res.Body,max+1));if err!=nil||len(b)>max{return nil,fmt.Errorf("invalid Starling response size")}
 var data map[string]any
 if err=json.Unmarshal(b,&data);err!=nil||data==nil{return nil,fmt.Errorf("invalid Starling response JSON")}
 switch req.Operation{
 case "banking.starling.accounts": if _,ok:=data["accounts"].([]any);!ok{return nil,fmt.Errorf("invalid accounts response")}
 case "banking.starling.balance": if _,ok:=data["clearedBalance"].(map[string]any);!ok{return nil,fmt.Errorf("invalid balance response")}
 case "banking.starling.transactions": if _,ok:=data["feedItems"].([]any);!ok{return nil,fmt.Errorf("invalid transaction response")}
 }
 h:=sha256.Sum256(b)
 return map[string]any{"provider":"starling","mode":"provider_sandbox","statusCode":res.StatusCode,"retrievedAt":time.Now().UTC().Format(time.RFC3339Nano),"responseSha256":hex.EncodeToString(h[:]),"data":data},nil
}
