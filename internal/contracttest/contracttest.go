// Package contracttest is a fixture-only test helper. No production connector
// constructor imports it or offers a network bypass.
package contracttest
import(
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "reflect"
 "strings"
 "testing"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
)
type Wire func(*http.Request)(*http.Response,error)
func(w Wire)RoundTrip(r *http.Request)(*http.Response,error){return w(r)}
type Case struct{
 Operation,Method,Host,Path,Auth string
 Input map[string]any
 Query map[string]string
 Status int
 Body string
 CheckBody func(*testing.T,map[string]any)
}
type Factory func(*http.Client)connector.Connector
func Run(t *testing.T,factory Factory,cases []Case){
 t.Helper()
 for _,c:=range cases{t.Run(c.Operation,func(t *testing.T){
  for _,scenario:=range []string{"success","401","403","429","timeout","malformed"}{t.Run(scenario,func(t *testing.T){
   calls:=0
   client:=&http.Client{Transport:Wire(func(r *http.Request)(*http.Response,error){
    calls++
    if r.Method!=c.Method||r.URL.Host!=c.Host||r.URL.Path!=c.Path||r.URL.Scheme!="https"{t.Fatal("wire route mismatch")}
    if r.Header.Get("Authorization")!=c.Auth{t.Fatal("wire auth mismatch")}
    q:=map[string]string{};for k,v:=range r.URL.Query(){if len(v)!=1{t.Fatal("duplicate query")};q[k]=v[0]}
    if len(q)!=len(c.Query)||len(q)>0&&!reflect.DeepEqual(q,c.Query){t.Fatal("wire query mismatch")}
    if c.CheckBody!=nil{
     if r.Body==nil{t.Fatal("missing request body")}
     var payload map[string]any;if err:=json.NewDecoder(r.Body).Decode(&payload);err!=nil{t.Fatal("invalid wire body")};c.CheckBody(t,payload)
    }
    status:=c.Status;body:=c.Body
    switch scenario{case "401":status=401;body="{\"error\":\"fixture-sensitive-token\"}"
    case "403":status=403;body="{\"error\":\"fixture-sensitive-token\"}"
    case "429":status=429;body="{\"error\":\"fixture-sensitive-token\"}"
    case "timeout":return nil,context.DeadlineExceeded
    case "malformed":status=200;body="fixture-sensitive-token not JSON"}
    return &http.Response{StatusCode:status,Header:http.Header{"Content-Type":{"application/json"},"Retry-After":{"3600"}},Body:io.NopCloser(strings.NewReader(body)),Request:r},nil
   })}
   native:=factory(client)
   req:=model.ExecutionRequest{Operation:c.Operation,Mode:"live",Input:c.Input}
   out,err:=native.Execute(context.Background(),req)
   if calls!=1{t.Fatalf("expected one bounded fixture attempt, got %d",calls)}
   if scenario=="success"{if err!=nil||out==nil{t.Fatalf("fixture success rejected: %v",err)};if out["statusCode"]!=c.Status{t.Fatal("wrong response status")};return}
   if err==nil||out!=nil{t.Fatal("failed provider response reported success")}
   if strings.Contains(err.Error(),"fixture-sensitive-token"){t.Fatal("provider error body leaked")}
   expected:=map[string]string{"401":"authentication_failed","403":"permission_denied","429":"rate_limited"}[scenario]
   if expected!=""{var pe *connector.ProviderError;if !errors.As(err,&pe)||pe.Code!=expected{t.Fatalf("expected safe provider error class %s",expected)}}
  })}
 })}
}
func CheckFields(expected map[string]any)func(*testing.T,map[string]any){
 return func(t *testing.T,got map[string]any){t.Helper();if !reflect.DeepEqual(got,expected){t.Fatal("wire payload mismatch")}}
}
