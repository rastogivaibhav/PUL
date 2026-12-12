package main

import (
 "bytes"
 "encoding/json"
 "flag"
 "fmt"
 "io"
 "log"
 "net/http"
 "net/url"
 "os"
 "regexp"
 "strings"
 "time"
)

func protectedToken()string{
 info,err:=os.Stdin.Stat();if err!=nil{log.Fatal("cannot inspect credential input")}
 if info.Mode()&os.ModeCharDevice!=0{log.Fatal("provide token on protected stdin (pipe from a secret manager or hidden prompt); never pass it as an argument")}
 b,err:=io.ReadAll(io.LimitReader(os.Stdin,4098));if err!=nil||len(b)>4097{log.Fatal("invalid credential input")}
 token:=strings.TrimSuffix(strings.TrimSuffix(string(b),"\n"),"\r");if token==""{log.Fatal("missing token")};return token
}
func connectionAPI(method,path string,payload any){
 var reader io.Reader
 if payload!=nil{b,err:=json.Marshal(payload);if err!=nil{log.Fatal("cannot encode request")};reader=bytes.NewReader(b)}
 u,err:=url.Parse(base());if err!=nil||u.User!=nil{log.Fatal("invalid runtime URL")}
 if u.Scheme!="https"&&!(u.Scheme=="http"&&(u.Hostname()=="127.0.0.1"||u.Hostname()=="localhost"||u.Hostname()=="::1")){log.Fatal("connection management requires loopback HTTP or HTTPS")}
 req,err:=http.NewRequest(method,base()+path,reader);if err!=nil{log.Fatal("cannot create request")}
 admin:=os.Getenv("PUL_ADMIN_TOKEN");if admin==""{log.Fatal("PUL_ADMIN_TOKEN required")}
 req.Header.Set("X-PUL-Admin-Token",admin);req.Header.Set("Content-Type","application/json")
 client:=&http.Client{Timeout:30*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 resp,err:=client.Do(req);if err!=nil{log.Fatal("connection API request failed")};defer resp.Body.Close()
 if resp.StatusCode<200||resp.StatusCode>=300{log.Fatalf("connection operation failed (HTTP %d)",resp.StatusCode)}
 copyPretty(io.LimitReader(resp.Body,1<<20))
}
func connectArgs(provider,id string,args []string,legacy bool){
 fs:=flag.NewFlagSet("connect",flag.ExitOnError);name:=fs.String("name","","connection name");app:=fs.String("app","","app ID");env:=fs.String("environment","local","app environment");defaultOp:=map[string]string{"github":"repo.github.search_code","gmail":"email.gmail.search"}[provider];ops:=fs.String("operations",defaultOp,"comma-separated approved operations");oauth:=fs.Bool("oauth",false,"browser authorization with registered GitHub app");source:=fs.String("source","env","legacy migration source: env or vault");expires:=fs.String("expires-at","","optional RFC3339 token expiry")
 if err:=fs.Parse(args);err!=nil{log.Fatal("invalid flags")}
 if fs.NArg()!=0||*app==""{log.Fatal("--app required; unexpected arguments rejected")}
 if id==""{if *name==""{log.Fatal("--name required")};id=provider+":"+*name}else if *name!=""{log.Fatal("name already specified")}
 if *ops==""{log.Fatal("--operations required for this provider")}
 var expiry *time.Time
 if *expires!=""{v,err:=time.Parse(time.RFC3339,*expires);if err!=nil{log.Fatal("invalid expiry timestamp")};expiry=&v}
 if !legacy&&*source!="env"{log.Fatal("--source only applies to migration")}
 if *oauth{if expiry!=nil{log.Fatal("OAuth expiry is set by provider")};if provider!="github"{log.Fatal("browser OAuth currently supported for GitHub only")};if legacy{log.Fatal("OAuth cannot be combined with legacy migration")};connectionAPI("POST","/v1/oauth/github/start",map[string]any{"id":id,"appId":*app,"environment":*env,"operations":strings.Split(*ops,",")});return}
 payload:=map[string]any{"id":id,"appId":*app,"environment":*env,"operations":strings.Split(*ops,","),"expiresAt":expiry}
 if legacy&&*source=="vault"{payload["source"]="vault";connectionAPI("POST","/v1/connections",payload);return}
 if legacy&&*source!="env"{log.Fatal("unsupported migration source")}
 token:=""
 if legacy{token=os.Getenv("PUL_CONNECTOR_"+strings.ToUpper(provider)+"_TOKEN");if token==""{log.Fatal("legacy env token missing; use protected stdin onboarding")}}else{token=protectedToken()}
 payload["token"]=token;connectionAPI("POST","/v1/connections",payload)
}
func supportedTokenProvider(p string)bool{return p=="github"||p=="gmail"||p=="slack"}
func connectCmd(args []string){if len(args)<1||!supportedTokenProvider(args[0]){log.Fatal("usage: pul connect github|gmail|slack --name <name> --app <app-id>")};connectArgs(args[0],"",args[1:],false)}
func connectionCmd(args []string){
 if len(args)==1&&args[0]=="list"{connectionAPI("GET","/v1/connections",nil);return}
 if len(args)<2{log.Fatal("usage: pul connection list|test|revoke|rotate|migrate <github:name>")}
 action,id:=args[0],args[1];provider,_,valid:=strings.Cut(id,":");if !valid||!supportedTokenProvider(provider)||strings.ContainsAny(id,"/?#"){log.Fatal("invalid connection ID")}
 if action=="migrate"{connectArgs(provider,id,args[2:],true);return}
 if action!="rotate"&&len(args)!=2{log.Fatal("unexpected arguments")}
 path:=fmt.Sprintf("/v1/connections/%s/%s",url.PathEscape(id),action)
 switch action{case "test","revoke":connectionAPI("POST",path,nil);case "rotate":fs:=flag.NewFlagSet("rotate",flag.ExitOnError);expiry:=fs.String("expires-at","","RFC3339 expiry");fs.Parse(args[2:]);if fs.NArg()!=0{log.Fatal("unexpected arguments")};payload:=map[string]any{"token":protectedToken()};if *expiry!=""{v,err:=time.Parse(time.RFC3339,*expiry);if err!=nil{log.Fatal("invalid expiry timestamp")};payload["expiresAt"]=v};connectionAPI("POST",path,payload);default:log.Fatal("unsupported connection action")}
}

var credentialField=regexp.MustCompile("^[a-z][a-z0-9_]{0,63}$")
func validCredentialField(s string)bool{return credentialField.MatchString(s)}
func readLegacyCredentialJSON(input io.Reader)(map[string]string,error){
 if file,ok:=input.(*os.File);ok{info,err:=file.Stat();if err!=nil||info.Mode()&os.ModeCharDevice!=0{return nil,fmt.Errorf("credential JSON requires protected stdin")}}
 b,err:=io.ReadAll(io.LimitReader(input,64<<10+1));if err!=nil||len(b)>64<<10{return nil,fmt.Errorf("invalid credential input")}
 var values map[string]string
 if json.Unmarshal(b,&values)!=nil||len(values)==0{return nil,fmt.Errorf("invalid credential JSON")}
 for k,v:=range values{if !validCredentialField(k)||v==""||len(v)>4096||strings.ContainsAny(v,"\x00\r\n"){return nil,fmt.Errorf("invalid credential field")}}
 return values,nil
}
