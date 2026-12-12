package rest

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "io"
 "mime"
 "net/http"
 "os"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/outbound"
 "github.com/vaibhav/pul/internal/secret"
)

// Generic REST is deliberately uncredentialed until destination-bound
// named credentials exist. No process-global bearer can cross origins.
type REST struct{client *http.Client}
func New(_ ...secret.Store)*REST{return &REST{}}
func(r *REST) Provider()string{return "rest"}
func(r *REST) Operations()[]model.Operation{return []model.Operation{
 {Name:"api.rest.get",Domain:"api",Provider:"rest",Verb:"get",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone,Description:"Generic uncredentialed HTTPS GET",RequiredInput:[]string{"url"}},
 {Name:"api.rest.post",Domain:"api",Provider:"rest",Verb:"post",Risk:model.RiskExternalWrite,ApprovalDefault:model.ApprovalRequired,Description:"Generic uncredentialed HTTPS POST",RequiredInput:[]string{"url"}},
}}
func(r *REST) allowed(raw string)error{return outbound.Allowed(raw,strings.Split(os.Getenv("PUL_REST_ALLOWLIST"),","))}
func(r *REST) Execute(ctx context.Context,req model.ExecutionRequest)(map[string]any,error){
 if err:=connector.ValidateRequest(r.Operations(),req);err!=nil{return nil,err}
 target:=connector.String(req.Input,"url")
 if err:=r.allowed(target);err!=nil{return nil,err}
 method:="GET";var body io.Reader
 if req.Operation=="api.rest.post"{method="POST";b,err:=json.Marshal(req.Input["body"]);if err!=nil||len(b)>outbound.MaxRequestBytes{return nil,fmt.Errorf("invalid REST body")};body=bytes.NewReader(b)}
 httpReq,err:=http.NewRequestWithContext(ctx,method,target,body);if err!=nil{return nil,fmt.Errorf("invalid REST request")}
 if method=="POST"{httpReq.Header.Set("content-type","application/json")}
 if headers,ok:=req.Input["headers"].(map[string]any);ok{if err:=outbound.ApplyHeaders(httpReq,headers);err!=nil{return nil,err}}
 host,err:=outbound.Host(target);if err!=nil{return nil,err}
 client:=r.client;if client==nil{client=outbound.Client(20*time.Second,host)}
 // Exactly one attempt, including timeout and non-2xx. Production client
 // has no proxy, keepalive or redirects; injected clients are tests only.
 resp,err:=client.Do(httpReq);if err!=nil{return nil,fmt.Errorf("REST provider request failed")};defer resp.Body.Close()
 b,err:=outbound.ReadBounded(resp.Body,64<<10);if err!=nil{return nil,err}
 if resp.StatusCode<200||resp.StatusCode>=300{return nil,connector.HTTPError("rest",resp.StatusCode)}
 media,_,_:=mime.ParseMediaType(resp.Header.Get("Content-Type"));if (media=="application/json"||strings.HasSuffix(media,"+json"))&&resp.StatusCode!=204&&!json.Valid(b){return nil,fmt.Errorf("invalid provider JSON response")}
 return map[string]any{"statusCode":resp.StatusCode,"body":string(b)},nil
}
func(r *REST) Health(context.Context)error{if os.Getenv("PUL_REST_ALLOWLIST")==""{return fmt.Errorf("PUL_REST_ALLOWLIST not configured")};return nil}
