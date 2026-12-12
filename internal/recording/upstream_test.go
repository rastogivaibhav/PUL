package recording
import("context";"io";"net/http";"strings";"testing")
type schemaTransport func(*http.Request)(*http.Response,error)
func(f schemaTransport)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestF17UpstreamDriftBoundary(t *testing.T){
 base:=[]byte(`{"type":"object","properties":{"count":{"type":"integer"}}}`)
 var calls int
 client:=&http.Client{Transport:schemaTransport(func(r *http.Request)(*http.Response,error){
  calls++;if r.Method!="GET"||r.Header.Get("Authorization")!=""||r.Header.Get("Cookie")!=""{t.Fatal("credential or method leak")}
  return &http.Response{StatusCode:200,Header:http.Header{"Content-Type":{"application/schema+json"}},Body:io.NopCloser(strings.NewReader(`{"type":"object","properties":{"count":{"type":"string"}}}`))},nil
 })}
 for _,target:=range []string{"http://schemas.example.com/schema","https://127.0.0.1/schema","https://unapproved.example.com/schema","https://schemas.example.com/schema?token=secret","https://a:b@schemas.example.com/schema"}{
  if _,err:=checkUpstream(context.Background(),base,target,[]string{"schemas.example.com"},client);err==nil{t.Fatal("destination accepted")}
 }
 if calls!=0{t.Fatal("denied destination contacted")}
 result,err:=checkUpstream(context.Background(),base,"https://schemas.example.com/schema",[]string{"schemas.example.com"},client);if err!=nil||!result.Breaking||len(result.ObservedDigest)!=71||calls!=1{t.Fatal("upstream drift not detected")}
}
