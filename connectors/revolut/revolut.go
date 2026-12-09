// Package revolut implements read-only Business Sandbox access.
package revolut

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "regexp"
 "strings"
 "time"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
)

const origin="https://sandbox-b2b.revolut.com/api/1.0"
var uid=regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
type Provider struct{secrets secret.Store;client *http.Client}
func New(s secret.Store)*Provider{return &Provider{secrets:s,client:&http.Client{Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}}
func(*Provider)Provider()string{return "revolut"}
func(*Provider)Operations()[]model.Operation{
 return []model.Operation{
 {Name:"banking.revolut.accounts",Domain:"banking",Provider:"revolut",Verb:"get",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone,Description:"List Revolut Business Sandbox accounts and balances"},
 {Name:"banking.revolut.balance",Domain:"banking",Provider:"revolut",Verb:"get",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone,Description:"Read a specific sandbox account balance",RequiredInput:[]string{"account_id"}},
 }
}
func(p *Provider)token()(string,error){
 if p.secrets==nil{return "",fmt.Errorf("Revolut sandbox token missing")}
 b,ok,err:=p.secrets.Get("connector/revolut/token")
 if err!=nil||!ok||strings.TrimSpace(string(b))==""{return "",fmt.Errorf("Revolut sandbox token missing")}
 return strings.TrimSpace(string(b)),nil
}
func(p *Provider)Health(context.Context)error{
 if _,err:=p.token();err!=nil{return err}
 _,err:=p.signingKey();return err
}
func(p *Provider)Execute(ctx context.Context,req model.ExecutionRequest)(map[string]any,error){
 path:="/accounts"
 switch req.Operation{
 case "banking.revolut.accounts":
 if len(req.Input)!=0{return nil,fmt.Errorf("unexpected account list input")}
 case "banking.revolut.balance":
 id,_:=req.Input["account_id"].(string);if len(req.Input)!=1||!uid.MatchString(id){return nil,fmt.Errorf("invalid account_id")}
 path+="/"+id
 default:return nil,fmt.Errorf("unsupported Revolut operation")
 }
 token,err:=p.token();if err!=nil{return nil,err}
 r,err:=http.NewRequestWithContext(ctx,http.MethodGet,origin+path,nil);if err!=nil{return nil,fmt.Errorf("invalid Revolut request")}
 r.Header.Set("Authorization","Bearer "+token);r.Header.Set("Accept","application/json");r.Header.Set("User-Agent","Rasvai-PUL-Sandbox/1.0")
 if err:=p.signRead(r);err!=nil{return nil,err}
 res,err:=p.client.Do(r);if err!=nil{return nil,fmt.Errorf("Revolut sandbox transport failed")}
 defer res.Body.Close()
 if res.StatusCode!=200{return nil,fmt.Errorf("Revolut sandbox HTTP %d",res.StatusCode)}
 const max=2<<20
 body,err:=io.ReadAll(io.LimitReader(res.Body,max+1));if err!=nil||len(body)>max{return nil,fmt.Errorf("invalid Revolut response size")}
 var data any
 if req.Operation=="banking.revolut.accounts"{
 var accounts []map[string]any
 if json.Unmarshal(body,&accounts)!=nil||accounts==nil{return nil,fmt.Errorf("invalid Revolut accounts response")}
 for _,account:=range accounts{if !validAccount(account){return nil,fmt.Errorf("invalid Revolut account fields")}}
 data=accounts
 }else{
 var account map[string]any
 if json.Unmarshal(body,&account)!=nil||!validAccount(account)||account["id"]!=req.Input["account_id"]{return nil,fmt.Errorf("invalid Revolut account response")}
 data=account
 }
 h:=sha256.Sum256(body)
 return map[string]any{"provider":"revolut","mode":"provider_sandbox","requestSigning":"ed25519","statusCode":res.StatusCode,"retrievedAt":time.Now().UTC().Format(time.RFC3339Nano),"responseSha256":hex.EncodeToString(h[:]),"data":data},nil
}
func validAccount(a map[string]any)bool{
 id,ok:=a["id"].(string);if !ok||!uid.MatchString(id){return false}
 c,ok:=a["currency"].(string);if !ok||len(c)!=3{return false}
 _,ok=a["balance"].(float64);return ok
}
