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
 "os"
 "regexp"
 "runtime"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

func cliFailure(message string,code int){fmt.Fprintln(os.Stderr,message);os.Exit(code)}
func localHTTPClient(timeout time.Duration)*http.Client{
 return &http.Client{Timeout:timeout,Transport:&http.Transport{Proxy:nil,DialContext:(&net.Dialer{Timeout:3*time.Second}).DialContext,ResponseHeaderTimeout:timeout,MaxResponseHeaderBytes:64<<10,DisableKeepAlives:true},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
}
var appIDPattern=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$")
func safeAppID(id string)bool{return appIDPattern.MatchString(id)}
var tokenPattern=regexp.MustCompile("^pul_[a-f0-9]{64}$")
func readTokenFile(path string)(string,error){
 info,err:=os.Lstat(path);if err!=nil||!info.Mode().IsRegular()||runtime.GOOS!="windows"&&info.Mode().Perm()&0077!=0{return "",fmt.Errorf("private regular token file required")}
 file,err:=os.Open(path);if err!=nil{return "",err};defer file.Close()
 raw,err:=io.ReadAll(io.LimitReader(file,4097));if err!=nil||len(raw)>4096{return "",fmt.Errorf("invalid token file")}
 token:=strings.TrimSpace(string(raw));if !tokenPattern.MatchString(token){return "",fmt.Errorf("invalid token file")};return token,nil
}
func loadTokenFiles()error{
 for _,key:=range []string{"PUL_ADMIN_TOKEN","PUL_APP_TOKEN"}{
  if path:=os.Getenv(key+"_FILE");path!=""{
   if os.Getenv(key)!=""{return fmt.Errorf("choose one token source")}
   token,err:=readTokenFile(path);if err!=nil{return err};if err:=os.Setenv(key,token);err!=nil{return err}
  }
 };return nil
}
func writeNewToken(path,token string)error{
 if !tokenPattern.MatchString(token){return fmt.Errorf("invalid issued token")}
 file,err:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if err!=nil{return err}
 if _,err=file.WriteString(token+"\n");err==nil{err=file.Sync()};if e:=file.Close();err==nil{err=e};if err!=nil{_ = os.Remove(path)};return err
}
func boundedCredentialInput(file *os.File,max int64)([]byte,error){
 info,err:=file.Stat();if err!=nil||info.Mode()&os.ModeCharDevice!=0{return nil,fmt.Errorf("protected stdin required")}
 if !info.Mode().IsRegular(){
  // A pipe with no EOF must never block onboarding forever.
  if err:=file.SetReadDeadline(time.Now().Add(5*time.Second));err!=nil{
   // Inherited shell pipes may be blocking descriptors without Go poller
   // support. Bound the CLI process read anyway. On timeout every caller
   // exits the process; the buffered result cannot block the reader.
   type outcome struct{data []byte;err error}
   done:=make(chan outcome,1)
   go func(){b,e:=io.ReadAll(io.LimitReader(file,max+1));done<-outcome{b,e}}()
   timer:=time.NewTimer(5*time.Second);defer timer.Stop()
   select{case result:=<-done:if result.err!=nil||int64(len(result.data))>max{return nil,fmt.Errorf("bounded credential read failed")};return result.data,nil
   case <-timer.C:return nil,fmt.Errorf("protected input timed out")}
  };defer file.SetReadDeadline(time.Time{})
 }else if runtime.GOOS!="windows"&&info.Mode().Perm()&0077!=0{return nil,fmt.Errorf("credential file must be private")}
 b,err:=io.ReadAll(io.LimitReader(file,max+1));if err!=nil||int64(len(b))>max{return nil,fmt.Errorf("bounded credential read failed")};return b,nil
}
func requestLocal(ctx context.Context,endpoint,method,path string,body any,auth func(*http.Request),timeout time.Duration)(int,[]byte,error){
 endpoint,err:=localProbeURL(endpoint);if err!=nil{return 0,nil,fmt.Errorf("local runtime URL required")}
 var reader io.Reader
 if body!=nil{raw,err:=json.Marshal(body);if err!=nil||len(raw)>1<<20{return 0,nil,fmt.Errorf("invalid request")};reader=bytes.NewReader(raw)}
 req,err:=http.NewRequestWithContext(ctx,method,endpoint+path,reader);if err!=nil{return 0,nil,fmt.Errorf("invalid request")}
 req.Header.Set("Content-Type","application/json");if auth!=nil{auth(req)}
 resp,err:=localHTTPClient(timeout).Do(req);if err!=nil{return 0,nil,fmt.Errorf("local runtime unavailable")};defer resp.Body.Close()
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,(16<<20)+1));if err!=nil||len(raw)>16<<20{return 0,nil,fmt.Errorf("runtime response exceeds limit")};return resp.StatusCode,raw,nil
}
func httpExit(status int)int{
 switch{case status>=200&&status<300:return 0;case status==401||status==403||status==424:return 3;case status==400||status==404||status==409||status==413:return 2;case status==429||status==502||status==503||status==504:return 5;default:return 7}
}
func cliRequest(method,path string,body any){
 code,raw,err:=requestLocal(context.Background(),base(),method,path,body,setAuth,90*time.Second)
 if err!=nil{cliFailure("local runtime request failed",7)}
 if path=="/ready"&&code!=200{cliFailure("local runtime not ready",7)}
 if exit:=httpExit(code);exit!=0{cliFailure(fmt.Sprintf("runtime request failed (HTTP %d)",code),exit)}
 copyPretty(bytes.NewReader(raw))
}
func issueAppToken(path string,payload any,filename string){
 if os.Getenv("PUL_ADMIN_TOKEN")==""{cliFailure("operator credential required",3)}
 // Reserve the destination before changing the runtime credential.
 file,err:=os.OpenFile(filename,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if err!=nil{cliFailure("cannot create protected token file",7)}
 code,raw,err:=requestLocal(context.Background(),base(),"POST",path,payload,setAuth,30*time.Second)
 if err!=nil||httpExit(code)!=0{file.Close();os.Remove(filename);if err!=nil{cliFailure("credential request uncertain; inspect app and rotate if needed",7)};cliFailure("credential request rejected",httpExit(code))}
 var result model.AppRegistrationResponse
 if json.Unmarshal(raw,&result)!=nil||!tokenPattern.MatchString(result.Token){file.Close();os.Remove(filename);cliFailure("invalid credential response; rotate to a new protected file",7)}
 if _,err=file.WriteString(result.Token+"\n");err==nil{err=file.Sync()};if e:=file.Close();err==nil{err=e};if err!=nil{os.Remove(filename);cliFailure("credential storage failed; rotate to a new protected file",7)}
 fmt.Println("Application credential stored in protected file; grant only required operations.")
}
func parseRunArgs(args []string)(model.ExecutionRequest,error){
 var req model.ExecutionRequest
 if len(args)==0||args[0]==""{return req,fmt.Errorf("operation required")}
 fs:=flag.NewFlagSet("run",flag.ContinueOnError);fs.SetOutput(io.Discard)
 app:=fs.String("app","","application ID");conn:=fs.String("connection","","named connection");idem:=fs.String("idempotency-key","","key");input:=fs.String("input","{}","JSON or @file");mode:=fs.String("mode","live","mode");ns:=fs.String("fixture-namespace","","explicit fixture namespace")
 if fs.Parse(args[1:])!=nil||fs.NArg()!=0||!safeAppID(*app)||(*mode!="live"&&*mode!="mock"&&*mode!="replay")||(*mode=="live"&&*ns!="")||(*mode!="live"&&*ns==""){return req,fmt.Errorf("invalid args or unavailable mode")}
 raw:=[]byte(*input)
 if strings.HasPrefix(*input,"@"){file,err:=os.Open(strings.TrimPrefix(*input,"@"));if err!=nil{return req,fmt.Errorf("invalid input file")};raw,err=io.ReadAll(io.LimitReader(file,(1<<20)+1));file.Close();if err!=nil{return req,err}}
 if len(raw)>1<<20||json.Unmarshal(raw,&req.Input)!=nil||req.Input==nil{return req,fmt.Errorf("invalid input")}
 req.Operation=args[0];req.Caller=model.Caller{App:*app};req.Connection=*conn;req.IdempotencyKey=*idem;req.Mode=*mode;req.FixtureNamespace=*ns
 return req,nil
}
func executionExit(status int,result model.ExecutionResult,mode string)int{
 switch result.Status{
 case model.ExecCompleted:if status==200&&result.Mode=="live"&&result.ProviderEffect=="confirmed_success"{return 0};return 7
 case model.ExecSimulated:if status==200&&(mode=="mock"||mode=="replay"){return 0};return 5
 case model.ExecApprovalRequired,model.ExecInProgress:return 4
 case model.ExecUncertain:return 6
 case model.ExecRejected,model.ExecExpired,model.ExecCancelled:return 3
 }
 return httpExit(status)
}
func runLocalExecution(ctx context.Context,endpoint,token string,req model.ExecutionRequest)(model.ExecutionResult,int){
 failed:=func(msg string,code int)(model.ExecutionResult,int){return model.ExecutionResult{Status:model.ExecFailed,Error:msg},code}
 if token==""{return failed("application credential required",3)}
 if _,err:=localProbeURL(endpoint);err!=nil{return failed("invalid local runtime configuration",2)}
 status,raw,err:=requestLocal(ctx,endpoint,"POST","/v1/execute",req,func(r *http.Request){r.Header.Set("Authorization","Bearer "+token);r.Header.Set("X-PUL-App",req.Caller.App)},90*time.Second)
 if err!=nil{return model.ExecutionResult{Status:model.ExecUncertain,ProviderEffect:"attempted_unknown",Error:"runtime outcome unavailable; reconcile before retrying"},6}
 var result model.ExecutionResult
 if json.Unmarshal(raw,&result)!=nil||result.Status==""{code:=httpExit(status);if code==0{code=7};return failed("runtime rejected request or returned invalid response",code)}
 code:=executionExit(status,result,req.Mode);if code==0&&result.Status!=model.ExecCompleted&&result.Status!=model.ExecSimulated{code=7}
 return result,code
}
