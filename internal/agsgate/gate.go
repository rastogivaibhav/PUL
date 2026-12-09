// Package agsgate makes a server-to-server governance evaluation before banking reads.
package agsgate

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

type Decision struct { ID string `json:"id"`; AgentID string `json:"agent_id"`; Verdict string `json:"verdict"` }
func Authorize(ctx context.Context, req model.ExecutionRequest) (Decision,error) {
 base:=strings.TrimRight(os.Getenv("PUL_AGS_URL"),"/")
 key:=os.Getenv("PUL_AGS_API_KEY")
 app:=os.Getenv("PUL_AGS_BANKING_APP")
 agent:=os.Getenv("PUL_AGS_BANKING_AGENT")
 if key==""||app==""||agent==""||req.Caller.App!=app||req.Caller.Agent!=agent {return Decision{},fmt.Errorf("AGS banking identity or configuration missing")}
 u,err:=url.Parse(base)
 if err!=nil||u.Scheme!="https"||u.Host==""||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||u.Path!="" {return Decision{},fmt.Errorf("AGS HTTPS origin required")}
 client:=&http.Client{Timeout:10*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 return evaluate(ctx,client,base,key,agent,req)
}
func evaluate(ctx context.Context, client *http.Client, base,key,agent string,req model.ExecutionRequest)(Decision,error){
 payload:=map[string]any{"agent_id":agent,"action_type":req.Operation,"target":"starling_sandbox","parameters":req.Input,"context":map[string]any{"pul_app":req.Caller.App,"input_hash":model.HashInput(req.Input),"environment":"sandbox"},"side_effect":"REVERSIBLE"}
 b,err:=json.Marshal(payload);if err!=nil{return Decision{},fmt.Errorf("invalid AGS request")}
 r,err:=http.NewRequestWithContext(ctx,http.MethodPost,base+"/evaluate",bytes.NewReader(b));if err!=nil{return Decision{},fmt.Errorf("invalid AGS request")}
 r.Header.Set("X-AGS-KEY",key);r.Header.Set("Content-Type","application/json");r.Header.Set("Accept","application/json")
 res,err:=client.Do(r);if err!=nil{return Decision{},fmt.Errorf("AGS unavailable")}
 defer res.Body.Close()
 if res.StatusCode!=200{return Decision{},fmt.Errorf("AGS returned HTTP %d",res.StatusCode)}
 raw,err:=io.ReadAll(io.LimitReader(res.Body,65537));if err!=nil||len(raw)>65536{return Decision{},fmt.Errorf("invalid AGS response")}
 var d Decision
 if json.Unmarshal(raw,&d)!=nil||d.ID==""||d.AgentID!=agent{return Decision{},fmt.Errorf("invalid AGS decision")}
 if d.Verdict!="PERMIT"&&d.Verdict!="PERMIT_LOG"{return d,fmt.Errorf("AGS did not permit action")}
 return d,nil
}
