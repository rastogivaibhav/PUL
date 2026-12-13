package mcpadapter

import (
 "bytes"
 "context"
 "errors"
 "io"
 "hash/fnv"
 "mime"
 "log/slog"
 "net"
 "net/http"
 "net/url"
 "strings"
 "sync"
 "time"

 "github.com/modelcontextprotocol/go-sdk/auth"
 "github.com/modelcontextprotocol/go-sdk/mcp"
 "github.com/vaibhav/pul/internal/model"
)

// RemoteLimits are process-local, intentionally bounded, and not a distributed
// admission or network-layer DoS guarantee.
type RemoteLimits struct {
 MaxSessions,MaxPerApp,MaxConcurrent,RequestsPerSecond int
 MaxAppConcurrent,AppRequestsPerSecond int
 IdleTTL,SessionTTL time.Duration
}
func (l RemoteLimits) validated()(RemoteLimits,error){
 if l.MaxSessions==0{l.MaxSessions=128};if l.MaxPerApp==0{l.MaxPerApp=8}
 if l.MaxConcurrent==0{l.MaxConcurrent=32};if l.RequestsPerSecond==0{l.RequestsPerSecond=64}
 if l.MaxAppConcurrent==0{l.MaxAppConcurrent=min(8,l.MaxConcurrent)};if l.AppRequestsPerSecond==0{l.AppRequestsPerSecond=min(16,l.RequestsPerSecond)}
 if l.MaxAppConcurrent<1||l.MaxAppConcurrent>l.MaxConcurrent||l.AppRequestsPerSecond<1||l.AppRequestsPerSecond>l.RequestsPerSecond{return l,errors.New("invalid application admission limits")}
 if l.IdleTTL==0{l.IdleTTL=2*time.Minute};if l.SessionTTL==0{l.SessionTTL=15*time.Minute}
 if l.MaxSessions<1||l.MaxSessions>512||l.MaxPerApp<1||l.MaxPerApp>l.MaxSessions||l.MaxConcurrent<1||l.MaxConcurrent>128||l.RequestsPerSecond<1||l.RequestsPerSecond>256||l.IdleTTL<time.Second||l.IdleTTL>5*time.Minute||l.SessionTTL<l.IdleTTL||l.SessionTTL>time.Hour{return l,errors.New("invalid remote limits")}
 return l,nil
}
type remoteLease struct{principal,app string;created,last time.Time}
type remoteBucket struct{window time.Time;requests,inflight int}
type remoteGateway struct {
 endpoint,host string
 limits RemoteLimits
 mu sync.Mutex
 sessions map[string]remoteLease
 window time.Time
 requests int
 slots chan struct{}
 // Fixed stripes deliberately share limits on hash collisions. No attacker-controlled map growth.
 buckets [256]remoteBucket
 sdk *mcp.StreamableHTTPHandler
 handler http.Handler
}
type remoteSessionKey struct{}
func validRemoteHost(host string)bool{
 if host==""||len(host)>255||strings.ContainsAny(host,"*/\\?#@ \t\r\n"){return false}
 u,err:=url.Parse("https://"+host);if err!=nil||u.Host!=host||u.Hostname()==""||u.Path!=""||u.User!=nil{return false}
 if p:=u.Port();p!=""{if _,err:=net.LookupPort("tcp",p);err!=nil{return false}}
 return true
}
// NewRemoteHandler exposes only MCP, never the PUL operator REST listener.
// TLS is mandatory at this boundary; no forwarded header can assert TLS.
func NewRemoteHandler(endpoint,host string,limits RemoteLimits)(http.Handler,error){
 if !validRemoteHost(host){return nil,errors.New("explicit MCP host required")}
 if _,err:=New(endpoint,"validation","pul_"+strings.Repeat("0",64));err!=nil{return nil,err}
 l,err:=limits.validated();if err!=nil{return nil,err}
 g:=&remoteGateway{endpoint:endpoint,host:host,limits:l,sessions:map[string]remoteLease{},slots:make(chan struct{},l.MaxConcurrent)}
 g.sdk=mcp.NewStreamableHTTPHandler(func(r *http.Request)*mcp.Server{
  info:=auth.TokenInfoFromContext(r.Context());if info==nil{return nil}
  a,ok:=info.Extra["adapter"].(*Adapter);id,_:=r.Context().Value(remoteSessionKey{}).(string)
  if !ok||id==""{return nil};return a.serverForSession(id,true)
 },&mcp.StreamableHTTPOptions{JSONResponse:true,SessionTimeout:l.IdleTTL,MaxRequestBodyBytes:maxRequest,Logger:slog.New(slog.NewTextHandler(io.Discard,nil))})
 g.handler=auth.RequireBearerToken(g.verify,&auth.RequireBearerTokenOptions{AllowMissingExpiration:true})(http.HandlerFunc(g.authorized))
 return g,nil
}
func remoteApp(r *http.Request)string{
 if r.URL.RawPath!=""||r.URL.RawQuery!=""||r.URL.ForceQuery||!strings.HasPrefix(r.URL.Path,"/mcp/"){return ""}
 app:=strings.TrimPrefix(r.URL.Path,"/mcp/");if !appID.MatchString(app){return ""};return app
}
func(g *remoteGateway) verify(ctx context.Context,token string,r *http.Request)(*auth.TokenInfo,error){
 app:=remoteApp(r);a,err:=New(g.endpoint,app,token);if err!=nil{return nil,auth.ErrInvalidToken}
 // Fresh authenticated runtime listing checks the current app token and state.
 // The runtime independently checks authorization at each tool dispatch.
 ctx,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel()
 if _,err=a.List(ctx);err!=nil{return nil,auth.ErrInvalidToken}
 return &auth.TokenInfo{UserID:model.Digest([]any{app,model.HashToken(token)}),Extra:map[string]any{"adapter":a}},nil
}
func(g *remoteGateway) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff")
 if r.TLS==nil{http.Error(w,"TLS required",400);return}
 if !strings.EqualFold(r.Host,g.host){http.Error(w,"invalid host",403);return}
 if remoteApp(r)==""{http.NotFound(w,r);return}
 if len(r.Header.Values("Origin"))!=0||r.Header.Get("Sec-Fetch-Site")=="cross-site"{http.Error(w,"browser origins not supported",403);return}
 if r.Method!="POST"&&r.Method!="DELETE"{w.Header().Set("Allow","POST, DELETE");http.Error(w,"method not allowed",405);return}
 if len(r.Header.Values("Authorization"))>1||len(r.Header.Values("Mcp-Session-Id"))>1||len(r.Header.Values("MCP-Protocol-Version"))>1||r.Header.Get("X-PUL-Admin-Token")!=""||r.Header.Get("X-PUL-App-Token")!=""||r.Header.Get("X-PUL-App")!=""||r.Header.Get("Cookie")!=""{http.Error(w,"ambiguous authentication",400);return}
 if id:=r.Header.Get("Mcp-Session-Id");id!=""&&!appToken.MatchString(id){http.Error(w,"invalid session identifier",400);return}
 if r.ContentLength>maxRequest{http.Error(w,"request too large",413);return}
 g.mu.Lock();now:=time.Now();if now.Sub(g.window)>=time.Second{g.window=now;g.requests=0}
 if g.requests>=g.limits.RequestsPerSecond{g.mu.Unlock();w.Header().Set("Retry-After","1");http.Error(w,"admission limit",429);return};g.requests++;g.mu.Unlock()
 select{case g.slots<-struct{}{}:defer func(){<-g.slots}();default:w.Header().Set("Retry-After","1");http.Error(w,"concurrency limit",429);return}
 ctx,cancel:=context.WithTimeout(r.Context(),100*time.Second);defer cancel()
 g.handler.ServeHTTP(w,r.WithContext(ctx))
}
func(g *remoteGateway) authorized(w http.ResponseWriter,r *http.Request){
 info:=auth.TokenInfoFromContext(r.Context());if info==nil{http.Error(w,"authentication required",401);return}
 app:=remoteApp(r);id:=r.Header.Get("Mcp-Session-Id")
 release,ok:=g.admitApp(app);if !ok{w.Header().Set("Retry-After","1");http.Error(w,"application admission limit",429);return};defer release()
 if version:=r.Header.Get("MCP-Protocol-Version");version!=""&&version!="2025-11-25"{http.Error(w,"unsupported protocol revision",400);return}
 method:=""
 if r.Method=="POST"{
  media,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||media!="application/json"{http.Error(w,"JSON content type required",415);return}
  raw,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,maxRequest));if err!=nil{http.Error(w,"invalid or oversized request",413);return}
  _=r.Body.Close();obj,err:=strictObject(raw);if err!=nil{http.Error(w,"invalid JSON request",400);return}
  method,_=obj["method"].(string);if obj["jsonrpc"]!="2.0"{http.Error(w,"invalid protocol",400);return}
  switch method{case "initialize","notifications/initialized","ping","tools/list","tools/call","notifications/cancelled":default:http.Error(w,"method unavailable",400);return}
  if method=="initialize"{params,ok:=obj["params"].(map[string]any);if !ok||params["protocolVersion"]!="2025-11-25"{http.Error(w,"unsupported protocol revision",400);return}}
  r.Body=io.NopCloser(bytes.NewReader(raw));r.ContentLength=int64(len(raw))
 }else if id==""||r.ContentLength!=0{http.Error(w,"invalid session termination",400);return}
 now:=time.Now()
 g.mu.Lock()
 for k,v:=range g.sessions{if now.Sub(v.last)>=g.limits.IdleTTL||now.Sub(v.created)>=g.limits.SessionTTL{delete(g.sessions,k)}}
 if id==""{
  if method!="initialize"{g.mu.Unlock();http.Error(w,"initialization required",400);return}
  n:=0;for _,v:=range g.sessions{if v.app==app{n++}}
  if len(g.sessions)>=g.limits.MaxSessions||n>=g.limits.MaxPerApp{g.mu.Unlock();w.Header().Set("Retry-After","1");http.Error(w,"session limit",429);return}
  id=model.GenerateToken()
  g.sessions[id]=remoteLease{principal:info.UserID,app:app,created:now,last:now}
  g.mu.Unlock()
  // The SDK receives the assigned random ID only for the new session.
  g.sdk.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),remoteSessionKey{},id)))
  if w.Header().Get("Mcp-Session-Id")!=id{g.mu.Lock();delete(g.sessions,id);g.mu.Unlock()}
  return
 }
 lease,ok:=g.sessions[id]
 if !ok||lease.principal!=info.UserID||lease.app!=app{g.mu.Unlock();http.Error(w,"session unavailable",404);return}
 if method=="initialize"{g.mu.Unlock();http.Error(w,"session already initialized",400);return}
 lease.last=now;g.sessions[id]=lease;g.mu.Unlock()
 g.sdk.ServeHTTP(w,r)
 if r.Method=="DELETE"{g.mu.Lock();delete(g.sessions,id);g.mu.Unlock()}
}

func(g *remoteGateway) admitApp(app string)(func(),bool){
 h:=fnv.New32a();_,_=h.Write([]byte(app));index:=h.Sum32()%uint32(len(g.buckets))
 g.mu.Lock();defer g.mu.Unlock();bucket:=&g.buckets[index];now:=time.Now()
 if now.Sub(bucket.window)>=time.Second{bucket.window=now;bucket.requests=0}
 if bucket.requests>=g.limits.AppRequestsPerSecond||bucket.inflight>=g.limits.MaxAppConcurrent{return nil,false}
 bucket.requests++;bucket.inflight++
 return func(){g.mu.Lock();g.buckets[index].inflight--;g.mu.Unlock()},true
}
