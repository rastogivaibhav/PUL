// Package mcpadapter is the scoped, transport-independent boundary for F12.
// The official SDK transport is deliberately separate; this package implements
// neither JSON-RPC nor MCP protocol negotiation.
package mcpadapter

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/http"
 "net/url"
 "regexp"
 "sort"
 "strconv"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/discovery"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/federation"
)

const maxRequest=1<<20
const maxResponse=16<<20
var appID=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$")
var appToken=regexp.MustCompile("^pul_[a-f0-9]{64}$")
var operationID=regexp.MustCompile("^[a-z][a-z0-9_.-]{0,100}$")
var connectionID=regexp.MustCompile("^[a-z][a-z0-9_]*:[a-z][a-z0-9_-]{0,63}$")
var receiptID=regexp.MustCompile("^rec_[0-9]{1,20}$")
var approvalID=regexp.MustCompile("^apr_pul_[a-f0-9]{64}$")
var idemKey=regexp.MustCompile("^[A-Za-z0-9._:-]{1,128}$")
var errUnavailable=errors.New("scoped local runtime unavailable")
var errArguments=errors.New("invalid tool arguments")
var errForbidden=errors.New("tool or receipt unavailable in this application scope")

// Adapter holds only an application credential. No operator token, provider
// token, ambient credential lookup, child process or direct provider transport.
type Adapter struct{ endpoint,app,token,correlation string; client *http.Client }

func New(endpoint,app,token string)(*Adapter,error){
 if !appID.MatchString(app)||!appToken.MatchString(token){return nil,errors.New("scoped application credential required")}
 u,err:=url.Parse(endpoint);if err!=nil||u.Scheme!="http"||u.User!=nil||u.Path!=""&&u.Path!="/"||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""{return nil,errors.New("explicit loopback runtime required")}
 port,err:=strconv.Atoi(u.Port());if err!=nil||port<1||port>65535{return nil,errors.New("invalid runtime port")}
 host:=u.Hostname();if host=="localhost"{host="127.0.0.1"}
 ip:=net.ParseIP(host);if ip==nil||!ip.IsLoopback(){return nil,errors.New("loopback runtime required")}
 return &Adapter{endpoint:"http://"+net.JoinHostPort(host,u.Port()),app:app,token:token,client:&http.Client{
  Timeout:90*time.Second,
  Transport:&http.Transport{Proxy:nil,DialContext:(&net.Dialer{Timeout:3*time.Second}).DialContext,DisableKeepAlives:true,MaxResponseHeaderBytes:64<<10},
  CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse},
 }},nil
}

// Every request has the same bound principal. The request path is fixed by
// adapter methods, not supplied by an agent. No automatic retries.
func(a *Adapter) request(ctx context.Context,method,path string,payload any)(int,[]byte,error){
 var reader io.Reader
 if payload!=nil{raw,err:=json.Marshal(payload);if err!=nil||len(raw)>maxRequest{return 0,nil,errArguments};reader=bytes.NewReader(raw)}
 req,err:=http.NewRequestWithContext(ctx,method,a.endpoint+path,reader);if err!=nil{return 0,nil,errUnavailable}
 req.Header.Set("Authorization","Bearer "+a.token)
 req.Header.Set("X-PUL-App",a.app)
 if path=="/v1/execute"&&a.correlation!=""{req.Header.Set("X-PUL-MCP-Correlation",a.correlation)}
 req.Header.Set("Content-Type","application/json")
 resp,err:=a.client.Do(req);if err!=nil{return 0,nil,errUnavailable};defer resp.Body.Close()
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,maxResponse+1));if err!=nil||len(raw)>maxResponse{return 0,nil,errUnavailable}
 return resp.StatusCode,raw,nil
}

type Tool struct{
 Name string `json:"name"`
 Operation string `json:"operation"`
 Description string `json:"description"`
 InputSchema map[string]any `json:"inputSchema"`
 op model.Operation
}

// Escape separator and underscore distinctly. The mapping is injective for
// the supported alphabet, and bounded names fail closed instead of truncating.
func ToolName(operation string)(string,error){
 if !operationID.MatchString(operation){return "",errArguments}
 name:="pul_op_"+strings.NewReplacer("_","_u",".","_d","-","_h").Replace(operation)
 if len(name)>128{return "",errArguments};return name,nil
}
func(a *Adapter) List(ctx context.Context)([]Tool,error){
 status,raw,err:=a.request(ctx,"GET","/v1/operations",nil)
 if err!=nil{return nil,errUnavailable};if status==401||status==403{return nil,errForbidden};if status!=200{return nil,errUnavailable}
 var ops []model.Operation;if json.Unmarshal(raw,&ops)!=nil||ops==nil||len(ops)>10000{return nil,errUnavailable}
 out:=[]Tool{};seen:=map[string]bool{}
 for _,op:=range ops{
  schemaType,_:=op.InputSchema["type"].(string)
  if op.ExecutionMode!="native"||op.Version!="legacy-v1"||schemaType!="object"{continue}
  requirement:=discovery.ConnectionRequirement(op)
  // Named credential and public-read adapters only in this initial slice.
  if requirement!="named_connection"&&requirement!="public_read"&&requirement!="operator_https_allowlist"{continue}
  name,err:=ToolName(op.Name);if err!=nil||seen[name]{return nil,errUnavailable};seen[name]=true
  props:=map[string]any{"input":op.InputSchema,"idempotencyKey":map[string]any{"type":"string","pattern":idemKey.String()}}
  required:=[]string{"input"}
  if requirement=="named_connection"{props["connection"]=map[string]any{"type":"string","pattern":connectionID.String()};required=append(required,"connection")}
  if op.Risk!=model.RiskRead{required=append(required,"idempotencyKey")}
  schema:=map[string]any{"type":"object","properties":props,"required":required,"additionalProperties":false}
  out=append(out,Tool{Name:name,Operation:op.Name,Description:op.Description,InputSchema:schema,op:op})
 }
 sort.Slice(out,func(i,j int)bool{return out[i].Name<out[j].Name})
 return out,nil
}

// Check duplicate members and nesting before decoding. Normalization must not
// turn an ambiguous request into a valid one before the runtime sees it.
func strictObject(raw []byte)(map[string]any,error){
 if len(raw)==0||len(raw)>maxRequest{return nil,errArguments}
 dec:=json.NewDecoder(bytes.NewReader(raw))
 var walk func(int)error
 walk=func(depth int)error{
  if depth>32{return errArguments}
  tok,err:=dec.Token();if err!=nil{return errArguments}
  d,ok:=tok.(json.Delim);if !ok{return nil}
  switch d{
  case '{':
   keys:=map[string]bool{}
   for dec.More(){k,err:=dec.Token();key,ok:=k.(string);if err!=nil||!ok||keys[key]{return errArguments};keys[key]=true;if err=walk(depth+1);err!=nil{return err}}
   last,err:=dec.Token();if err!=nil||last!=json.Delim('}'){return errArguments}
  case '[':
   for dec.More(){if err=walk(depth+1);err!=nil{return err}}
   last,err:=dec.Token();if err!=nil||last!=json.Delim(']'){return errArguments}
  default:return errArguments
  };return nil
 }
 if walk(0)!=nil{return nil,errArguments};if _,err:=dec.Token();err!=io.EOF{return nil,errArguments}
 var data map[string]any;if json.Unmarshal(raw,&data)!=nil||data==nil{return nil,errArguments};return data,nil
}

type Result struct{
 Status string `json:"status"`
 Mode string `json:"mode,omitempty"`
 ReceiptID string `json:"receiptId,omitempty"`
 ApprovalID string `json:"approvalId,omitempty"`
 ProviderEffect string `json:"providerEffect,omitempty"`
 ErrorCode string `json:"errorCode,omitempty"`
 IsError bool `json:"isError"`
 Data map[string]any `json:"data,omitempty"`
 DataPolicy string `json:"dataPolicy,omitempty"`
}
func fail(code string)Result{return Result{Status:"failed",ErrorCode:code,IsError:true}}
func projectResult(status model.ExecutionStatus,mode,id,approval,effect string)Result{
 r:=Result{Status:string(status),IsError:true}
 if receiptID.MatchString(id){r.ReceiptID=id}
 if approvalID.MatchString(approval){r.ApprovalID=approval}
 switch mode{case "live","mock","replay","record":r.Mode=mode}
 switch effect{case "not_attempted","attempted_unknown","confirmed_success","confirmed_failure","none_simulated":r.ProviderEffect=effect}
 switch status{
 case model.ExecCompleted:
  if r.Mode=="live"&&r.ProviderEffect=="confirmed_success"&&r.ReceiptID!=""{r.IsError=false}else{r.Status="uncertain";r.ErrorCode="outcome_unverified"}
 case model.ExecApprovalRequired:
  if r.ApprovalID!=""&&r.ReceiptID!=""&&r.ProviderEffect=="not_attempted"{r.IsError=false}else{r.Status="failed";r.ErrorCode="invalid_approval_evidence"}
 case model.ExecInProgress:
  if r.ReceiptID!=""{r.IsError=false}else{r.Status="uncertain";r.ErrorCode="outcome_unverified"}
 case model.ExecUncertain:r.ErrorCode="reconcile_before_retry"
 case model.ExecFailed,model.ExecRejected,model.ExecExpired,model.ExecCancelled:r.ErrorCode="execution_not_completed"
 case model.ExecSimulated:r.ErrorCode="simulation_not_live"
 default:return fail("invalid_runtime_result")
 };return r
}

func(a *Adapter) Call(ctx context.Context,name string,raw json.RawMessage)Result{
 // Fresh authenticated listing prevents stale session grants from selecting
 // tools. The runtime independently revalidates each request at dispatch.
 tools,err:=a.List(ctx);if err!=nil{return fail("scope_unavailable")}
 var selected *Tool
 for i:=range tools{if tools[i].Name==name{selected=&tools[i];break}}
 if selected==nil{return fail("unknown_or_forbidden_tool")}
 data,err:=strictObject(raw);if err!=nil{return fail("invalid_arguments")}
 for k:=range data{if k!="input"&&k!="connection"&&k!="idempotencyKey"{return fail("invalid_arguments")}}
 input,ok:=data["input"].(map[string]any);if !ok||connector.ValidateInput(selected.op,input)!=nil{return fail("invalid_arguments")}
 conn:="";if v,exists:=data["connection"];exists{conn,ok=v.(string);if !ok||!connectionID.MatchString(conn)||!strings.HasPrefix(conn,selected.op.Provider+":"){return fail("invalid_arguments")}}
 if discovery.ConnectionRequirement(selected.op)=="named_connection"{if conn==""{return fail("connection_required")}}else if conn!=""{return fail("invalid_arguments")}
 key:="";if v,exists:=data["idempotencyKey"];exists{key,ok=v.(string);if !ok||!idemKey.MatchString(key){return fail("invalid_arguments")}}
 if (selected.op.Risk!=model.RiskRead||federation.IsOutboundConnection(conn))&&key==""{return fail("idempotency_key_required")}
 req:=model.ExecutionRequest{Operation:selected.Operation,OperationVersion:selected.op.Version,Mode:"live",Connection:conn,Caller:model.Caller{App:a.app},Input:input,IdempotencyKey:key}
 if ctx.Err()!=nil{return fail("cancelled_before_dispatch")}
 status,body,err:=a.request(ctx,"POST","/v1/execute",req)
 if err!=nil{return Result{Status:"uncertain",ProviderEffect:"attempted_unknown",ErrorCode:"reconcile_before_retry",IsError:true}}
 if status==401{return fail("not_authorized")}
 // Decode only known evidence fields. Do not copy arbitrary output or errors.
 var result struct{Status model.ExecutionStatus;Mode string;ReceiptID string;ApprovalID string;ProviderEffect string;Output map[string]any}
 decodeErr:=json.Unmarshal(body,&result)
 if status==403{
  if decodeErr==nil&&result.Status==model.ExecFailed&&result.ProviderEffect=="not_attempted"{
   denied:=projectResult(result.Status,result.Mode,result.ReceiptID,result.ApprovalID,result.ProviderEffect);denied.Status="denied";denied.ErrorCode="not_authorized";return denied
  };return fail("not_authorized")
 }
 if decodeErr!=nil||result.Status==""{return Result{Status:"uncertain",ProviderEffect:"attempted_unknown",ErrorCode:"reconcile_before_retry",IsError:true}}
 projected:=projectResult(result.Status,result.Mode,result.ReceiptID,result.ApprovalID,result.ProviderEffect)
 if projected.ErrorCode=="invalid_runtime_result"{return Result{Status:"uncertain",ProviderEffect:"attempted_unknown",ErrorCode:"reconcile_before_retry",IsError:true}}
 if !projected.IsError&&(status!=200&&status!=202||projected.Status=="completed"&&status!=200||projected.Status=="approval_required"&&status!=202){return Result{Status:"uncertain",ReceiptID:projected.ReceiptID,ProviderEffect:"attempted_unknown",ErrorCode:"reconcile_before_retry",IsError:true}}
 if projected.Status=="completed"&&!projected.IsError{
  projected.Data=projectOutput(selected.Operation,result.Output,a.token)
  projected.DataPolicy="allowlisted_metadata_only"
  if len(projected.Data)==0{projected.Data=nil;projected.DataPolicy="withheld"}
 }
 return projected
}
func(a *Adapter) Receipt(ctx context.Context,id string)(Result,error){
 if !receiptID.MatchString(id){return Result{},errArguments}
 status,body,err:=a.request(ctx,"GET","/v1/receipts/"+id,nil)
 if err!=nil{return Result{},errUnavailable};if status==401||status==403||status==404{return Result{},errForbidden};if status!=200{return Result{},errUnavailable}
 var rec struct{ID string;App string;ExecutionStatus model.ExecutionStatus;Mode string;ApprovalID string;ProviderEffect string;PolicyDecision string}
 if json.Unmarshal(body,&rec)!=nil||rec.ID!=id||rec.App!=a.app{return Result{},errForbidden}
 out:=projectResult(rec.ExecutionStatus,rec.Mode,rec.ID,rec.ApprovalID,rec.ProviderEffect)
 if rec.PolicyDecision=="deny"&&rec.ProviderEffect=="not_attempted"&&rec.ExecutionStatus==model.ExecFailed{out.Status="denied";out.ErrorCode="not_authorized"}
 return out,nil
}
