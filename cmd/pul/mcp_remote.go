package main

import(
 "context"
 "crypto/tls"
 "errors"
 "flag"
 "io"
 "log"
 "net"
 "net/http"
 "os"
 "os/signal"
 "runtime"
 "syscall"
 "time"
 "github.com/vaibhav/pul/internal/mcpadapter"
)

func mcpRemoteCmd(args []string){
 fs:=flag.NewFlagSet("mcp remote",flag.ContinueOnError);fs.SetOutput(io.Discard)
 listen:=fs.String("listen","","explicit TLS listener")
 host:=fs.String("host","","exact external host authority")
 cert:=fs.String("tls-cert","","TLS certificate file")
 key:=fs.String("tls-key","","TLS private key file")
 oauthFile:=fs.String("oauth-config","","private OAuth resource server configuration file")
 endpoint:=fs.String("runtime","http://127.0.0.1:8080","local PUL runtime")
 if fs.Parse(args)!=nil||fs.NArg()!=0||*listen==""||*host==""||*cert==""||*key==""{cliFailure("invalid remote MCP startup arguments",2)}
 if !cleanMCPEnvironment(os.Environ()){cliFailure("remote MCP requires a clean environment",3)}
 if _,port,err:=net.SplitHostPort(*listen);err!=nil||port==""{cliFailure("invalid remote listen address",2)}
 certificate,err:=newRemoteCertificate(*cert,*key,*host);if err!=nil{cliFailure("TLS certificate or private key invalid",3)}
 var oauthConfig *mcpadapter.RemoteOAuthConfig
 if *oauthFile!=""{raw,e:=readRemotePrivateFile(*oauthFile,64<<10);if e!=nil{cliFailure("OAuth configuration must be a private regular file",3)};oauthConfig,e=mcpadapter.ParseRemoteOAuthConfig(raw);if e!=nil{cliFailure("invalid OAuth configuration",2)}}
 handler,err:=mcpadapter.NewRemoteHandlerWithOAuth(*endpoint,*host,mcpadapter.RemoteLimits{},oauthConfig);if err!=nil{cliFailure("invalid remote MCP configuration",2)}
 srv:=&http.Server{Addr:*listen,Handler:handler,ReadHeaderTimeout:5*time.Second,ReadTimeout:15*time.Second,WriteTimeout:110*time.Second,IdleTimeout:30*time.Second,MaxHeaderBytes:16<<10,TLSConfig:&tls.Config{MinVersion:tls.VersionTLS12,GetCertificate:certificate.get}}
 ctx,cancel:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer cancel()
 listener,err:=net.Listen("tcp",*listen);if err!=nil{cliFailure("remote MCP listener unavailable",7)}
 bounded:=newRemoteListener(listener,128);defer bounded.Close()
 go func(){ticker:=time.NewTicker(30*time.Second);defer ticker.Stop();for{select{case <-ctx.Done():return;case <-ticker.C:if certificate.reload()!=nil{log.Print("remote MCP certificate reload rejected; retaining last valid certificate until expiry")}}}}()
 result:=make(chan error,1);go func(){result<-srv.ServeTLS(bounded,"","")}()
 select{case err:=<-result:if !errors.Is(err,http.ErrServerClosed){cliFailure("remote MCP listener unavailable",7)}
 case <-ctx.Done():shutdown,stop:=context.WithTimeout(context.Background(),100*time.Second);defer stop();if srv.Shutdown(shutdown)!=nil{_ = srv.Close();cliFailure("remote MCP shutdown incomplete",7)}}
}

func readRemotePrivateFile(path string,max int64)([]byte,error){return readRemoteRegularFile(path,max,true)}
func readRemoteRegularFile(path string,max int64,private bool)([]byte,error){
 before,err:=os.Lstat(path);if err!=nil||!before.Mode().IsRegular()||(private&&runtime.GOOS!="windows"&&before.Mode().Perm()&0077!=0)||before.Size()>max{return nil,errors.New("invalid private file")}
 f,err:=os.Open(path);if err!=nil{return nil,err};defer f.Close()
 opened,err:=f.Stat();if err!=nil||!os.SameFile(before,opened)||!opened.Mode().IsRegular()||(private&&runtime.GOOS!="windows"&&opened.Mode().Perm()&0077!=0){return nil,errors.New("private file changed")}
 raw,err:=io.ReadAll(io.LimitReader(f,max+1));if err!=nil||int64(len(raw))>max{return nil,errors.New("private file read failed")};return raw,nil
}
