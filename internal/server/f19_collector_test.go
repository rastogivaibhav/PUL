package server

import(
 "bytes"
 "encoding/json"
 "io"
 "net"
 "net/http"
 "net/url"
 "os"
 "strings"
 "testing"
 "time"
)

// The consolidated gate starts a checksum-pinned real upstream collector.
// Ordinary local regression has no dependency on a collector process.
func TestF19ActualOTLPCollector(t *testing.T){
 endpoint:=os.Getenv("PUL_F19_TEST_COLLECTOR")
 if endpoint==""{t.Skip("actual collector exercised by dedicated CI step")}
 u,err:=url.Parse(endpoint)
 if err!=nil||u.Scheme!="http"||u.Host!="127.0.0.1:4318"||u.Path!=""||u.RawQuery!=""||u.User!=nil{t.Fatal("explicit loopback collector required")}
 ready:=false
 for i:=0;i<50;i++{c,e:=net.DialTimeout("tcp",u.Host,100*time.Millisecond);if e==nil{c.Close();ready=true;break};time.Sleep(100*time.Millisecond)}
 if !ready{t.Fatal("collector did not listen")}
 h:=f07Setup(t,"sqlite")
 h.run(t,"read","fixture-idempotency-secret",200)
 pending:=h.run(t,"write","fixture-approval",202)
 if w:=h.call("POST","/v1/approvals/"+pending.ApprovalID+"/approve","{}","admin");w.Code!=200{t.Fatal("approval failed")}
 h.run(t,"deny","denied",403)
 w:=h.call("GET","/v1/telemetry","","a");if w.Code!=200{t.Fatal("telemetry snapshot failed")}
 noFixtureLeak(t,w.Body.String())
 var signals map[string]json.RawMessage;if json.Unmarshal(w.Body.Bytes(),&signals)!=nil{t.Fatal("invalid snapshot")}
 client:=&http.Client{Timeout:5*time.Second,Transport:&http.Transport{Proxy:nil},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 for _,signal:=range []string{"traces","metrics","logs"}{
  if len(signals[signal])==0{t.Fatal("missing signal",signal)}
  resp,e:=client.Post(endpoint+"/v1/"+signal,"application/json",bytes.NewReader(signals[signal]));if e!=nil{t.Fatal("collector request failed",signal)}
  raw,e:=io.ReadAll(io.LimitReader(resp.Body,65536));resp.Body.Close()
  if e!=nil||resp.StatusCode!=200{t.Fatal("collector rejected signal",signal,resp.StatusCode)}
  var response struct{Partial map[string]json.RawMessage `json:"partialSuccess"`}
  if json.Unmarshal(raw,&response)!=nil{t.Fatal("invalid collector response",signal)}
  for k,v:=range response.Partial{if strings.HasPrefix(k,"rejected")&&string(v)!="0"&&string(v)!=`"0"`{t.Fatal("collector rejected partial signal",signal)};if k=="errorMessage"&&string(v)!=`""`{t.Fatal("collector partial error",signal)}}
 }
 if h.c.calls.Load()!=2{t.Fatal("collector altered dispatch")}
}
