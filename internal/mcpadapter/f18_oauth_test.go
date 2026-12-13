package mcpadapter
import(
 "context"
 "encoding/json"
 "io"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
 "github.com/vaibhav/pul/internal/model"
)
type f18OAuthRoundTrip func(*http.Request)(*http.Response,error)
func(f f18OAuthRoundTrip)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestF18OAuthResourceBoundary(t *testing.T){
 scoped:=model.GenerateToken()
 cfg:=RemoteOAuthConfig{Issuer:"https://identity.example.com",IntrospectionURL:"https://identity.example.com/introspect",ClientID:"fixture-client",ClientSecret:"fixture-secret",Bindings:map[string]OAuthBinding{"a":{Subject:"fixture-subject",ClientID:"fixture-consumer",AppToken:scoped}}}
 verifier,err:=newOAuthVerifier(cfg,"mcp.example.com");if err!=nil{t.Fatal(err)}
 claims:=map[string]any{"active":true,"iss":cfg.Issuer,"sub":"fixture-subject","client_id":"fixture-consumer","aud":[]string{"https://mcp.example.com/mcp/a"},"scope":"pul:mcp","exp":time.Now().Add(time.Minute).Unix(),"token_type":"Bearer"}
 verifier.client=&http.Client{Transport:f18OAuthRoundTrip(func(r *http.Request)(*http.Response,error){
  user,pass,ok:=r.BasicAuth();if !ok||user!=cfg.ClientID||pass!=cfg.ClientSecret||r.URL.String()!=cfg.IntrospectionURL||r.Method!="POST"{t.Error("wrong introspection request")}
  if r.ParseForm()!=nil||r.Form.Get("token")!="fixture-oauth-access"{t.Error("wrong token introspection")}
  raw,_:=json.Marshal(claims)
  return &http.Response{StatusCode:200,Header:http.Header{"Content-Type":{"application/json"}},Body:io.NopCloser(strings.NewReader(string(raw)))},nil
 })}
 if _,_,err:=verifier.verify(context.Background(),"a","fixture-oauth-access");err!=nil{t.Fatal("valid OAuth token rejected")}
 for _,key:=range []string{"active","iss","sub","client_id","aud","scope","exp"}{
  old:=claims[key];delete(claims,key)
  if _,_,err:=verifier.verify(context.Background(),"a","fixture-oauth-access");err==nil{t.Fatal("missing claim accepted",key)}
  claims[key]=old
 }
 claims["Active"]=true;if _,_,err:=verifier.verify(context.Background(),"a","fixture-oauth-access");err==nil{t.Fatal("case-aliased claims accepted")};delete(claims,"Active")
 claims["aud"]=[]string{"https://mcp.example.com/mcp/b"};if _,_,err:=verifier.verify(context.Background(),"a","fixture-oauth-access");err==nil{t.Fatal("wrong audience accepted")}
 claims["aud"]=[]string{"https://mcp.example.com/mcp/a"};claims["active"]=false
 if _,_,err:=verifier.verify(context.Background(),"a","fixture-oauth-access");err==nil{t.Fatal("revoked OAuth token accepted")}
 claims["active"]=true;claims["exp"]=time.Now().Add(-time.Minute).Unix()
 if _,_,err:=verifier.verify(context.Background(),"a","fixture-oauth-access");err==nil{t.Fatal("expired OAuth token accepted")}
 claims["exp"]=time.Now().Add(time.Minute).Unix()
 if _,_,err:=verifier.verify(context.Background(),"b","fixture-oauth-access");err==nil{t.Fatal("unmapped app accepted")}
 backend:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+scoped||r.Header.Get("X-PUL-App")!="a"{w.WriteHeader(401);return}
  w.Write([]byte("[]"))
 }));defer backend.Close()
 h,err:=NewRemoteHandlerWithOAuth(backend.URL,"mcp.example.com",RemoteLimits{},&cfg);if err!=nil{t.Fatal(err)}
 g:=h.(*remoteGateway);g.oauth=verifier
 r:=httptest.NewRequest("GET","https://mcp.example.com/.well-known/oauth-protected-resource/mcp/a",nil);w:=httptest.NewRecorder();h.ServeHTTP(w,r)
 var metadata map[string]any;if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&metadata)!=nil||metadata["resource"]!="https://mcp.example.com/mcp/a"||strings.Contains(w.Body.String(),scoped)||strings.Contains(w.Body.String(),cfg.ClientSecret){t.Fatal("invalid protected resource metadata")}
 r=httptest.NewRequest("POST","https://mcp.example.com/mcp/a",nil);w=httptest.NewRecorder();h.ServeHTTP(w,r)
 if w.Code!=401||!strings.Contains(w.Header().Get("WWW-Authenticate"),"resource_metadata="){t.Fatal("missing OAuth challenge",w.Code)}
 init:=`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"fixture","version":"1"}}}`
 call:=func(token,session,body string)*httptest.ResponseRecorder{
  r:=httptest.NewRequest("POST","https://mcp.example.com/mcp/a",strings.NewReader(body));r.Header.Set("Authorization","Bearer "+token);r.Header.Set("Accept","application/json, text/event-stream");r.Header.Set("Content-Type","application/json");if session!=""{r.Header.Set("Mcp-Session-Id",session)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 w=call("fixture-oauth-access","",init);id:=w.Header().Get("Mcp-Session-Id");if w.Code!=200||id==""{t.Fatal("OAuth session failed",w.Code)}
 w=call("fixture-oauth-access",id,`{"jsonrpc":"2.0","method":"notifications/initialized"}`);if w.Code!=202{t.Fatal("OAuth initialization failed")}
 claims["active"]=false
 if w=call("fixture-oauth-access",id,`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`);w.Code!=401{t.Fatal("revocation not checked")}
 if w=call(scoped,id,`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`);w.Code!=404{t.Fatal("direct token took OAuth session")}
 if w=call(scoped,"",init);w.Code!=200{t.Fatal("existing scoped bearer auth broken")}
}
