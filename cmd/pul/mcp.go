package main

import (
 "context"
 "flag"
 "io"
 "os"
 "os/signal"
 "strings"
 "syscall"

 "github.com/vaibhav/pul/internal/mcpadapter"
)

// Refuse known credential-bearing environments. The launcher must start this
// process from a minimal environment, not from the operator/runtime shell.
// This is not protection from an arbitrary same-user debugger or parent.
func cleanMCPEnvironment(env []string)bool{
 for _,entry:=range env{
  key,_,_:=strings.Cut(entry,"=");key=strings.ToUpper(key)
  if strings.HasPrefix(key,"PUL_"){return false}
  for _,part:=range []string{"TOKEN","SECRET","PASSWORD","API_KEY","APIKEY","CREDENTIAL","PRIVATE_KEY","ACCESS_KEY","AUTHORIZATION","AUTH_KEY"}{if strings.Contains(key,part){return false}}
 }
 return true
}
func mcpCmd(args []string){
 if len(args)>0&&args[0]=="remote"{mcpRemoteCmd(args[1:]);return}
 if len(args)==0||args[0]!="serve"{cliFailure("usage: pul mcp serve --app <id> --token-file <private-file>",2)}
 fs:=flag.NewFlagSet("mcp serve",flag.ContinueOnError);fs.SetOutput(io.Discard)
 app:=fs.String("app","","application identity")
 path:=fs.String("token-file","","scoped application credential file")
 endpoint:=fs.String("runtime","http://127.0.0.1:8080","explicit local runtime")
 if fs.Parse(args[1:])!=nil||fs.NArg()!=0||!safeAppID(*app)||*path==""{cliFailure("invalid MCP startup arguments",2)}
 if !cleanMCPEnvironment(os.Environ()){cliFailure("MCP requires a clean credential-free environment; use only the scoped token file",3)}
 token,err:=readTokenFile(*path);if err!=nil{cliFailure("invalid scoped credential file",3)}
 a,err:=mcpadapter.New(*endpoint,*app,token);if err!=nil{cliFailure("invalid scoped MCP runtime configuration",2)}
 ctx,cancel:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer cancel()
 if err=a.Serve(ctx);err!=nil&&ctx.Err()==nil{cliFailure("scoped MCP session unavailable or closed with an error",7)}
}
