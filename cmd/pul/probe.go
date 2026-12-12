package main

import (
 "bytes"
 "context"
 "encoding/json"
 "flag"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/url"
 "os"
 "regexp"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

type probeReport struct{
 Status string `json:"status"`
 Reason string `json:"reason,omitempty"`
 Operation string `json:"operation,omitempty"`
 ObservedAt time.Time `json:"observedAt"`
 DurationMs int64 `json:"durationMs"`
 ReceiptID string `json:"receiptId,omitempty"`
 ResponseDigest string `json:"responseDigest,omitempty"`
 ProviderBodyDigest string `json:"providerBodyDigest,omitempty"`
}
var probeOps=map[string]bool{
 "repo.github.search_code":true,"ticket.jira.search":true,"chat.slack.auth_test":true,"email.gmail.search":true,"ticket.servicenow.search":true,"api.rest.get":true,
 "economics.ons.datasets":true,"economics.ons.dataset":true,"environment.ea.latest_readings":true,"company.companies_house.profile":true,"company.companies_house.search":true,
}
var probeDigest=regexp.MustCompile("^[a-f0-9]{64}$")
var probeReceipt=regexp.MustCompile("^rec_[0-9]+$")
func localProbeURL(raw string)(string,error){
 u,err:=url.Parse(raw);if err!=nil||u.Scheme!="http"||u.User!=nil||u.Path!=""&&u.Path!="/"||u.RawQuery!=""||u.Fragment!=""||u.Port()==""{return "",fmt.Errorf("explicit local HTTP runtime required")}
 host:=u.Hostname();if host=="localhost"{host="127.0.0.1"}
 ip:=net.ParseIP(host);if ip==nil||!ip.IsLoopback(){return "",fmt.Errorf("loopback runtime required")}
 return "http://"+net.JoinHostPort(host,u.Port()),nil
}
func runProbe(ctx context.Context,endpoint,token string,req model.ExecutionRequest,allowed bool)(report probeReport){
 started:=time.Now();report=probeReport{Status:"BLOCKED",ObservedAt:started.UTC()}
 defer func(){report.DurationMs=time.Since(started).Milliseconds()}()
 if !probeOps[req.Operation]{report.Reason="operation_not_in_read_probe_allowlist";return}
 report.Operation=req.Operation
 if !allowed{report.Reason="explicit_live_read_opt_in_required";return}
 if token==""||req.Caller.App==""{report.Reason="application_credentials_missing";return}
 endpoint,err:=localProbeURL(endpoint);if err!=nil{report.Reason="invalid_local_runtime";return}
 req.Mode="live";req.IdempotencyKey="";req.Caller=model.Caller{App:req.Caller.App}
 body,err:=json.Marshal(req);if err!=nil||len(body)>1<<20{report.Reason="invalid_probe_input";return}
 request,err:=http.NewRequestWithContext(ctx,"POST",endpoint+"/v1/execute",bytes.NewReader(body));if err!=nil{report.Reason="invalid_probe_request";return}
 request.Header.Set("Content-Type","application/json");request.Header.Set("Authorization","Bearer "+token);request.Header.Set("X-PUL-App",req.Caller.App)
 client:=&http.Client{Timeout:90*time.Second,Transport:&http.Transport{Proxy:nil,DisableKeepAlives:true},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 response,err:=client.Do(request);if err!=nil{report.Reason="runtime_unavailable";return};defer response.Body.Close()
 if response.StatusCode==401||response.StatusCode==403||response.StatusCode==409||response.StatusCode==424{report.Reason="authorization_or_connection_not_ready";return}
 raw,err:=io.ReadAll(io.LimitReader(response.Body,(4<<20)+1))
 report.Status="FAILED";report.Reason="provider_outcome_not_confirmed"
 if err!=nil||len(raw)>4<<20{return}
 var result model.ExecutionResult
 if json.Unmarshal(raw,&result)!=nil{return}
 if probeReceipt.MatchString(result.ReceiptID){report.ReceiptID=result.ReceiptID}
 if response.StatusCode!=200||result.Status!=model.ExecCompleted||result.Mode!="live"||result.ProviderEffect!="confirmed_success"||report.ReceiptID==""||result.Output==nil{return}
 switch result.Output["mode"]{case "dry_run","catalog_only","synthetic_sandbox","mock","replay":report.Reason="synthetic_result_rejected";return}
 report.Status="OBSERVED";report.Reason="runtime_reported_live_success_requires_environment_review"
 report.ResponseDigest=model.Digest(result.Output)
 if strings.HasPrefix(req.Operation,"economics.ons.")||strings.HasPrefix(req.Operation,"environment.ea.")||strings.HasPrefix(req.Operation,"company.companies_house."){if digest,ok:=result.Output["responseSha256"].(string);ok&&probeDigest.MatchString(digest){report.ProviderBodyDigest="sha256:"+digest}}
 return
}
func probeCmd(args []string){
 if len(args)==0{fmt.Println(`{"status":"BLOCKED","reason":"read_operation_required"}`);os.Exit(2)}
 fs:=flag.NewFlagSet("probe",flag.ContinueOnError);fs.SetOutput(io.Discard)
 app:=fs.String("app","","app");conn:=fs.String("connection","","connection");input:=fs.String("input-file","","protected JSON input file");allowed:=fs.Bool("allow-live-read",false,"explicit live read consent")
 if fs.Parse(args[1:])!=nil||fs.NArg()!=0{fmt.Println(`{"status":"BLOCKED","reason":"invalid_probe_arguments"}`);os.Exit(2)}
 data:=map[string]any{}
 if *input!=""{file,err:=os.Open(*input);if err!=nil{fmt.Println(`{"status":"BLOCKED","reason":"invalid_input_file"}`);os.Exit(2)};raw,err:=io.ReadAll(io.LimitReader(file,(1<<20)+1));file.Close();if err!=nil||len(raw)>1<<20||json.Unmarshal(raw,&data)!=nil||data==nil{fmt.Println(`{"status":"BLOCKED","reason":"invalid_input_file"}`);os.Exit(2)}}
 report:=runProbe(context.Background(),base(),os.Getenv("PUL_APP_TOKEN"),model.ExecutionRequest{Operation:args[0],Connection:*conn,Caller:model.Caller{App:*app},Input:data},*allowed)
 json.NewEncoder(os.Stdout).Encode(report)
 if report.Status=="BLOCKED"{os.Exit(3)};if report.Status!="OBSERVED"{os.Exit(5)}
}
