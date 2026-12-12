package main

import (
 "context"
 "flag"
 "fmt"
 "io"
 "net/url"
 "os"
 "strings"
 "time"
)

type bindArgs map[string]string
func(b bindArgs)String()string{return "explicit local bindings"}
func(b bindArgs)Set(raw string)error{alias,id,ok:=strings.Cut(raw,"=");if !ok||alias==""||id==""||b[alias]!=""{return fmt.Errorf("invalid or duplicate binding")};b[alias]=id;return nil}
func configCmd(args []string){
 if len(args)==0{cliFailure("config validate|plan|apply|export|events required",2)}
 action:=args[0];args=args[1:];path:=""
 if action!="export"&&action!="events"{if len(args)==0{cliFailure("explicit config file required",2)};path=args[0];args=args[1:]}
 fs:=flag.NewFlagSet("config",flag.ContinueOnError);fs.SetOutput(io.Discard)
 app:=fs.String("app","","target app");profile:=fs.String("profile","","profile");digest:=fs.String("plan-digest","","reviewed digest");revision:=fs.Uint64("expected-revision",0,"reviewed revision");confirm:=fs.Bool("confirm",false,"explicit operator apply confirmation");bindings:=bindArgs{};fs.Var(bindings,"bind","alias=provider:name")
 if fs.Parse(args)!=nil||fs.NArg()!=0{cliFailure("invalid config arguments",2)}
 if os.Getenv("PUL_ADMIN_TOKEN")==""{cliFailure("operator credential required",3)}
 var payload any;method:="POST";endpoint:="/v1/config/"+action
 switch action{
 case "export","events":if !safeAppID(*app){cliFailure("target app required",2)};method="GET";endpoint+="?"+url.Values{"app":{*app}}.Encode()
 case "validate","plan","apply":
  file,err:=os.Open(path);if err!=nil{cliFailure("config file unavailable",2)};raw,err:=io.ReadAll(io.LimitReader(file,(64<<10)+1));file.Close();if err!=nil||len(raw)>64<<10{cliFailure("invalid config file",2)}
  if action!="validate"&&(!safeAppID(*app)||*profile==""){cliFailure("target app and profile required",2)}
  data:=map[string]any{"yaml":string(raw),"app":*app,"profile":*profile,"bindings":bindings}
  if action=="apply"{explicit:=false;fs.Visit(func(f *flag.Flag){if f.Name=="expected-revision"{explicit=true}});if !*confirm||*digest==""||!explicit{cliFailure("apply requires explicit confirmation and reviewed digest/revision",2)};data["confirm"]=true;data["planDigest"]=*digest;data["expectedRevision"]=*revision}
  payload=data
 default:cliFailure("unknown config action",2)
 }
 status,raw,err:=requestLocal(context.Background(),base(),method,endpoint,payload,setAuth,15*time.Second);if err!=nil{cliFailure("config request failed",7)}
 if code:=httpExit(status);code!=0{cliFailure("config operation rejected; re-plan if stale",code)}
 fmt.Print(string(raw))
}
