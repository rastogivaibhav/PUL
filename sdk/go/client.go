// Package pulclient is a thin, scoped client for the local PUL v1 runtime.
package pulclient
import(
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"
)
var endpointPattern=regexp.MustCompile("^http://127[.]0[.]0[.]1:([0-9]{1,5})/?$")
var appPattern=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$")
var tokenPattern=regexp.MustCompile("^pul_[a-f0-9]{64}$")
var receiptPattern=regexp.MustCompile("^rec_[0-9]{1,20}$")
var operationPattern=regexp.MustCompile("^[a-z][a-z0-9_.-]{0,127}$")
type Client struct{endpoint,app,token string;http *http.Client}
type Result struct{
 Status string `json:"status"`
 RawStatus string `json:"rawStatus"`
 ReceiptID string `json:"receiptId,omitempty"`
 ApprovalID string `json:"approvalId,omitempty"`
 ProviderEffect string `json:"providerEffect,omitempty"`
 Mode string `json:"mode,omitempty"`
 HTTPStatus int `json:"httpStatus"`
 Output map[string]any `json:"output,omitempty"`
}
func(r Result)Confirmed()bool{return r.Status=="completed"&&r.Mode=="live"&&r.ProviderEffect=="confirmed_success"}
func New(endpoint,app,token string)(*Client,error){
 m:=endpointPattern.FindStringSubmatch(endpoint);if len(m)!=2||!appPattern.MatchString(app)||!tokenPattern.MatchString(token){return nil,errors.New("explicit loopback and scoped app token required")}
 port,_:=strconv.Atoi(m[1]);if port<1||port>65535{return nil,errors.New("invalid port")}
 return &Client{strings.TrimSuffix(endpoint,"/"),app,token,&http.Client{Timeout:30*time.Second,Transport:&http.Transport{DisableKeepAlives:true},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(c *Client) request(ctx context.Context,method,path string,payload any)(int,[]byte,error){
 var body io.Reader
 if payload!=nil{raw,err:=json.Marshal(payload);if err!=nil||len(raw)>1<<20{return 0,nil,errors.New("invalid input")};body=bytes.NewReader(raw)}
 req,err:=http.NewRequestWithContext(ctx,method,c.endpoint+path,body);if err!=nil{return 0,nil,errors.New("invalid request")}
 req.Header.Set("Authorization","Bearer "+c.token);req.Header.Set("X-PUL-App",c.app);req.Header.Set("Content-Type","application/json")
 // DisableKeepAlives avoids transparent replay on stale pooled connections.
 resp,err:=c.http.Do(req);if err!=nil{return 0,nil,errors.New("runtime outcome unavailable; reconcile before retry")};defer resp.Body.Close()
 if resp.StatusCode>=300&&resp.StatusCode<400{return 0,nil,errors.New("redirect refused")}
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,(4<<20)+1));if err!=nil||len(raw)>4<<20{return 0,nil,errors.New("runtime outcome unavailable; reconcile before retry")}
 return resp.StatusCode,raw,nil
}
func decodeResult(raw []byte,code int)(Result,error){
 var v struct{Status string;ExecutionStatus string;ReceiptID string;ID string;ApprovalID string;ProviderEffect string;Mode string;Output map[string]any}
 if json.Unmarshal(raw,&v)!=nil{return Result{},errors.New("runtime outcome unavailable; reconcile before retry")}
 status:=v.Status;if status==""{status=v.ExecutionStatus};if status==""{status="unknown"};known:=status
 switch status{case "completed","approval_required","in_progress","failed","rejected","expired","cancelled","uncertain","simulated":default:known="unknown"}
 id:=v.ReceiptID;if id==""{id=v.ID}
 return Result{known,status,id,v.ApprovalID,v.ProviderEffect,v.Mode,code,v.Output},nil
}
func(c *Client) Execute(ctx context.Context,operation,connection string,input map[string]any,idempotencyKey string)(Result,error){
 if !operationPattern.MatchString(operation)||input==nil||idempotencyKey==""||len(idempotencyKey)>128{return Result{},errors.New("invalid execution")}
 code,raw,err:=c.request(ctx,"POST","/v1/execute",map[string]any{"operation":operation,"connection":connection,"input":input,"mode":"live","idempotencyKey":idempotencyKey});if err!=nil{return Result{},err};return decodeResult(raw,code)
}
func(c *Client) status(ctx context.Context,path,id string)(Result,error){
 if !receiptPattern.MatchString(id){return Result{},errors.New("invalid ID")}
 code,raw,err:=c.request(ctx,"GET",path+id,nil);if err!=nil||code!=200{return Result{},errors.New("execution unavailable")};return decodeResult(raw,code)
}
func(c *Client) Execution(ctx context.Context,id string)(Result,error){return c.status(ctx,"/v1/executions/",id)}
func(c *Client) Receipt(ctx context.Context,id string)(Result,error){return c.status(ctx,"/v1/receipts/",id)}
func(c *Client) Search(ctx context.Context,query,pageToken string,limit int)(json.RawMessage,error){
 if limit<1||limit>100{return nil,errors.New("invalid limit")}
 q:=url.Values{"q":{query},"pageToken":{pageToken},"limit":{strconv.Itoa(limit)}}
 code,raw,err:=c.request(ctx,"GET","/v1/search?"+q.Encode(),nil);if err!=nil||code!=200||!json.Valid(raw){return nil,errors.New("search unavailable")};return raw,nil
}

func(c *Client) Cancel(ctx context.Context,id string)(Result,error){
 if !receiptPattern.MatchString(id){return Result{},errors.New("invalid ID")}
 code,raw,err:=c.request(ctx,"POST","/v1/executions/"+id+"/cancel",map[string]any{});if err!=nil{return Result{},err};return decodeResult(raw,code)
}

// ReplayRecorded never selects live execution or falls back to a provider.
func(c *Client) ReplayRecorded(ctx context.Context,operation,connection string,input map[string]any,idempotencyKey string)(Result,error){
 if !operationPattern.MatchString(operation)||connection==""||input==nil||idempotencyKey==""||len(idempotencyKey)>128{return Result{},errors.New("invalid replay")}
 code,raw,err:=c.request(ctx,"POST","/v1/execute",map[string]any{"operation":operation,"connection":connection,"input":input,"mode":"replay","fixtureNamespace":"recorded","idempotencyKey":idempotencyKey});if err!=nil{return Result{},err};return decodeResult(raw,code)
}
