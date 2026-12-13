package mcpadapter

import (
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "sync"
 "testing"
 "time"
 "github.com/vaibhav/pul/internal/model"
)

func TestF18RemoteAuthAndSessionBoundary(t *testing.T) {
 a,b:=model.GenerateToken(),model.GenerateToken()
 var mu sync.Mutex
 active:=map[string]string{"a":a,"b":b}
 runtime:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  mu.Lock();token:=active[r.Header.Get("X-PUL-App")];mu.Unlock()
  if token==""||r.Header.Get("Authorization")!="Bearer "+token{w.WriteHeader(401);return}
  if r.URL.Path!="/v1/operations"||r.Method!="GET"{t.Error("unexpected upstream path");w.WriteHeader(404);return}
  w.Header().Set("Content-Type","application/json");w.Write([]byte("[]"))
 }));defer runtime.Close()
 h,err:=NewRemoteHandler(runtime.URL,"mcp.example.com",RemoteLimits{MaxSessions:4,MaxPerApp:2,MaxConcurrent:8,RequestsPerSecond:100,IdleTTL:time.Second,SessionTTL:2*time.Second});if err!=nil{t.Fatal(err)}
 invoke:=func(method,path,token,session,origin,body string,tls bool)*httptest.ResponseRecorder{
  scheme:="http";if tls{scheme="https"};r:=httptest.NewRequest(method,scheme+"://mcp.example.com"+path,strings.NewReader(body))
  r.Header.Set("Accept","application/json, text/event-stream");r.Header.Set("Content-Type","application/json")
  if token!=""{r.Header.Set("Authorization","Bearer "+token)};if session!=""{r.Header.Set("Mcp-Session-Id",session)};if origin!=""{r.Header.Set("Origin",origin)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 init:=`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"fixture","version":"1"}}}`
 list:=`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`
 if w:=invoke("POST","/mcp/a",a,"","",init,false);w.Code!=400{t.Fatal("plaintext accepted",w.Code)}
 if w:=invoke("POST","/mcp/a","","","",init,true);w.Code!=401{t.Fatal("missing auth accepted",w.Code)}
 if w:=invoke("POST","/mcp/a",b,"","",init,true);w.Code!=401{t.Fatal("foreign app credential accepted",w.Code)}
 if w:=invoke("POST","/mcp/a",a,"","https://untrusted.example",init,true);w.Code!=403{t.Fatal("origin accepted",w.Code)}
 if w:=invoke("GET","/v1/apps",a,"","","",true);w.Code!=404{t.Fatal("admin API exposed",w.Code)}
 w:=invoke("POST","/mcp/a",a,"","",init,true);id:=w.Header().Get("Mcp-Session-Id")
 if w.Code!=200||id==""{t.Fatal("initialize failed",w.Code)}
 if w:=invoke("POST","/mcp/a",a,id,"",`{"jsonrpc":"2.0","method":"notifications/initialized"}`,true);w.Code!=202{t.Fatal("initialized failed",w.Code)}
 if w:=invoke("POST","/mcp/b",b,id,"",list,true);w.Code!=404&&w.Code!=403{t.Fatal("cross-app session accepted",w.Code)}
 w=invoke("POST","/mcp/a",a,id,"",list,true);var result map[string]any
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&result)!=nil||result["result"]==nil{t.Fatal("list failed",w.Code)}
 if w:=invoke("POST","/mcp/a",a,id,"",strings.Replace(list,`"id":2`,`"id":2,"id":3`,1),true);w.Code!=400{t.Fatal("duplicate JSON accepted",w.Code)}
 mu.Lock();active["a"]=model.GenerateToken();replacement:=active["a"];mu.Unlock()
 if w:=invoke("POST","/mcp/a",a,id,"",list,true);w.Code!=401{t.Fatal("rotated token accepted",w.Code)}
 if w:=invoke("POST","/mcp/a",replacement,id,"",list,true);w.Code!=404&&w.Code!=403{t.Fatal("new token inherited old session",w.Code)}
 w=invoke("POST","/mcp/b",b,"","",init,true);other:=w.Header().Get("Mcp-Session-Id");if w.Code!=200||other==""{t.Fatal("another app blocked",w.Code)}
 time.Sleep(1100*time.Millisecond)
 if w:=invoke("POST","/mcp/b",b,other,"",list,true);w.Code!=404{t.Fatal("idle session still usable",w.Code)}
}

func TestF18RemoteLimitsValidation(t *testing.T){
 if _,err:=NewRemoteHandler("http://192.168.1.2:8080","mcp.example.com",RemoteLimits{});err==nil{t.Fatal("remote upstream allowed")}
 if _,err:=NewRemoteHandler("http://127.0.0.1:8080","*",RemoteLimits{});err==nil{t.Fatal("wildcard host allowed")}
}

func TestF18RemoteAdmissionBoundaries(t *testing.T){
 l,err:=(RemoteLimits{MaxSessions:2,MaxPerApp:1,MaxConcurrent:2,RequestsPerSecond:3,MaxAppConcurrent:1,AppRequestsPerSecond:2,IdleTTL:time.Second,SessionTTL:2*time.Second}).validated();if err!=nil{t.Fatal(err)}
 g:=&remoteGateway{limits:l}
 release,ok:=g.admitApp("a");if !ok{t.Fatal("first request denied")}
 if _,ok:=g.admitApp("a");ok{t.Fatal("app concurrency cap bypassed")};release()
 release,ok=g.admitApp("a");if !ok{t.Fatal("second request denied")};release()
 if _,ok:=g.admitApp("a");ok{t.Fatal("app rate cap bypassed")}
}
