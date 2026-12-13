package server

import (
 "errors"
 "context"
 "net/http"
 "net"
 "os"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/federation"
)

func(s *Server) resolveConnector(ctx context.Context,req model.ExecutionRequest,op model.Operation,app model.App)(connector.Connector,string,error){
 if !s.validFederationRequest(req,true){return nil,"",errors.New("federation admission changed or unavailable")}
 if federation.IsOutboundConnection(req.Connection){return s.resolveFederationOutbound(req,op,app)}
 if req.Connection!=""{
  if s.connections==nil{return nil,"",errors.New("named connection broker unavailable")}
  return s.connections.ResolveBound(ctx,req.Connection,app,op)
 }
 if op.ReviewDigest!=""{return nil,"",errors.New("reviewed operation requires versioned named connection")}
 if s.requireNamed&&os.Getenv("PUL_ALLOW_LEGACY_GLOBAL_CREDENTIALS")!="true"{
  switch req.Operation{case "economics.ons.datasets","economics.ons.dataset","environment.ea.latest_readings","api.rest.get":default:return nil,"",errors.New("named connection required; unsupported legacy providers require explicit compatibility opt-in")}
 }
 c,ok:=s.reg.ConnectorForOperation(req.Operation);if !ok{return nil,"",errors.New("connector unavailable")};return c,"legacy-unversioned",nil
}
func(s *Server) connectionAdmin(w http.ResponseWriter,r *http.Request)bool{
 if ok,reason:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":reason});return false}
 if s.connections==nil{write(w,503,map[string]string{"error":"encrypted connection broker unavailable"});return false}
 w.Header().Set("Cache-Control","no-store")
 return true
}
func(s *Server) listConnections(w http.ResponseWriter,r *http.Request){
 if !s.connectionAdmin(w,r){return}
 result,err:=s.connections.List();if err!=nil{write(w,500,map[string]string{"error":"connection listing failed"});return};write(w,200,result)
}
func(s *Server) createConnection(w http.ResponseWriter,r *http.Request){
 if !s.connectionAdmin(w,r){return}
 s.appMutation.Lock();defer s.appMutation.Unlock()
 var in struct{ID string `json:"id"`;AppID string `json:"appId"`;Environment string `json:"environment"`;Operations []string `json:"operations"`;ExpiresAt *time.Time `json:"expiresAt,omitempty"`;Token string `json:"token"`;Source string `json:"source,omitempty"`}
 if !decodeRequest(w,r,&in){return}
 app,ok:=s.st.GetApp(in.AppID);if !ok||app.Status!="active"||app.Environment!=in.Environment{write(w,400,map[string]string{"error":"invalid app or environment"});return}
 spec:=connections.Connection{ID:in.ID,Provider:strings.SplitN(in.ID,":",2)[0],AppID:in.AppID,Environment:in.Environment,Operations:in.Operations,ExpiresAt:in.ExpiresAt}
 var result connections.Connection;var err error
 switch in.Source{
 case "":result,err=s.connections.Create(r.Context(),spec,in.Token)
 case "vault":if in.Token!=""{write(w,400,map[string]string{"error":"migration must select a single credential source"});return};result,err=s.connections.MigrateVault(r.Context(),spec)
 default:write(w,400,map[string]string{"error":"unsupported migration source"});return
 }
 if err!=nil{write(w,400,map[string]string{"error":"connection creation or verification failed"});return};write(w,201,result)
}
func(s *Server) mutateConnection(w http.ResponseWriter,r *http.Request){
 if !s.connectionAdmin(w,r){return}
 s.appMutation.Lock();defer s.appMutation.Unlock()
 parts:=strings.Split(strings.TrimPrefix(r.URL.Path,"/v1/connections/"),"/");if len(parts)!=2{write(w,400,map[string]string{"error":"invalid connection action"});return}
 var result connections.Connection;var err error
 switch parts[1]{
 case "test":result,err=s.connections.Test(r.Context(),parts[0])
 case "revoke":result,err=s.connections.Revoke(parts[0])
 case "rotate":
  var in struct{Token string `json:"token"`;ExpiresAt *time.Time `json:"expiresAt,omitempty"`}
  if !decodeRequest(w,r,&in){return};result,err=s.connections.Rotate(r.Context(),parts[0],in.Token,in.ExpiresAt)
 default:write(w,400,map[string]string{"error":"unsupported connection action"});return
 }
 if errors.Is(err,connections.ErrReauth){write(w,409,map[string]string{"error":"reauth_required"});return};if err!=nil{write(w,400,map[string]string{"error":"connection operation or verification failed"});return};write(w,200,result)
}

func(s *Server) beginGitHubOAuth(w http.ResponseWriter,r *http.Request){
 if !s.connectionAdmin(w,r){return}
 s.appMutation.Lock();defer s.appMutation.Unlock()
 var in struct{ID string `json:"id"`;AppID string `json:"appId"`;Environment string `json:"environment"`;Operations []string `json:"operations"`}
 if !decodeRequest(w,r,&in){return}
 app,ok:=s.st.GetApp(in.AppID);if !ok||app.Status!="active"||app.Environment!=in.Environment{write(w,400,map[string]string{"error":"invalid app or environment"});return}
 result,err:=s.connections.BeginOAuth(connections.Connection{ID:in.ID,Provider:"github",AppID:in.AppID,Environment:in.Environment,Operations:in.Operations})
 if err!=nil{write(w,400,map[string]string{"error":"OAuth authorization could not start"});return};write(w,200,result)
}
func(s *Server) githubOAuthCallback(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("Referrer-Policy","no-referrer");w.Header().Set("Content-Security-Policy","default-src 'none'");w.Header().Set("X-Content-Type-Options","nosniff")
 // Never accept a forwarded callback or credentials supplied in headers.
 peer,_,peerErr:=net.SplitHostPort(r.RemoteAddr)
 if s.connections==nil||peerErr!=nil||net.ParseIP(peer)==nil||!net.ParseIP(peer).IsLoopback()||r.TLS!=nil||r.Header.Get("Forwarded")!=""||r.Header.Get("X-Forwarded-Host")!=""||r.Header.Get("X-Forwarded-Proto")!=""||r.Header.Get("X-Forwarded-For")!=""{http.Error(w,"OAuth callback rejected",400);return}
 s.appMutation.Lock();defer s.appMutation.Unlock()
 _,err:=s.connections.FinishOAuth(r.Context(),"http://"+r.Host+r.URL.RequestURI(),func(c connections.Connection)bool{app,ok:=s.st.GetApp(c.AppID);return ok&&app.Status=="active"&&app.Environment==c.Environment})
 if err!=nil{http.Error(w,"OAuth callback rejected; restart authorization if necessary",400);return}
 w.Header().Set("Content-Type","text/plain; charset=utf-8");w.Write([]byte("PUL connection authorized. Close this window and run pul connection test."))
}
