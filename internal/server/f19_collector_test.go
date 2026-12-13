package server

import(
 "bytes"
 "encoding/json"
 "io"
 "net"
 "net/http"
 "net/url"
 "os"
 "reflect"
 "errors"
 "sync"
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
 // An independent loopback sink observes what the actual collector exports,
 // not merely what the receiver acknowledges. No payload is logged.
 listener,err:=net.Listen("tcp","127.0.0.1:4319");if err!=nil{t.Fatal("collector sink unavailable")}
 defer listener.Close()
 received:=map[string][]byte{};var mu sync.Mutex;invalid:=false
 sink:=&http.Server{ReadHeaderTimeout:2*time.Second,ReadTimeout:3*time.Second,WriteTimeout:3*time.Second,MaxHeaderBytes:16<<10,Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  mu.Lock();defer mu.Unlock()
  if r.Method!="POST"||r.Header.Get("Content-Type")!="application/json"||r.Header.Get("Content-Encoding")!=""||(r.URL.Path!="/v1/traces"&&r.URL.Path!="/v1/metrics"&&r.URL.Path!="/v1/logs"){invalid=true;w.WriteHeader(400);return}
  raw,e:=io.ReadAll(http.MaxBytesReader(w,r.Body,1<<20));if e!=nil||received[r.URL.Path]!=nil{invalid=true;w.WriteHeader(400);return}
  received[r.URL.Path]=raw;w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte("{}"))
 })}
 go func(){_ = sink.Serve(listener)}();defer sink.Close()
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
 deadline:=time.Now().Add(5*time.Second)
 for {mu.Lock();count:=len(received);bad:=invalid;mu.Unlock();if bad{t.Fatal("invalid collector exporter request")};if count==3{break};if time.Now().After(deadline){t.Fatal("collector did not export all three signals")};time.Sleep(20*time.Millisecond)}
 mu.Lock();defer mu.Unlock()
 for _,signal:=range []string{"traces","metrics","logs"}{
  if e:=compareCollectorExport(signals[signal],received["/v1/"+signal]);e!=nil{t.Fatal("collector roundtrip mismatch",signal,e)}
  noFixtureLeak(t,string(received["/v1/"+signal]))
 }
 if invalid||h.c.calls.Load()!=2{t.Fatal("collector altered dispatch")}
 t.Log("Actual collector exported all three OTLP signals with matching counts, identifiers, stage attributes, timestamps and values; no sensitive fixture data")
}

// The OTLP protobuf JSON writer can emit optional zero-valued fields absent
// from the input. Permit only known protocol defaults, never arbitrary extra
// fields or non-zero values. Compare every other field and array element.
func compareCollectorExport(expected,actual []byte)error{
 var a,b any
 if len(expected)>1<<20||len(actual)>1<<20||json.Unmarshal(expected,&a)!=nil||json.Unmarshal(actual,&b)!=nil{return errors.New("invalid bounded exporter JSON")}
 if !compareOTLPValue(a,b){return errors.New("exported structure or value differs")}
 return nil
}
func compareOTLPValue(a,b any)bool{
 switch x:=a.(type){
 case map[string]any:
  y,ok:=b.(map[string]any);if !ok{return false}
  for k,v:=range x{actual,present:=y[k];if !present||!compareOTLPValue(v,actual){return false}}
  for k,v:=range y{if _,ok:=x[k];!ok&&!otlpDefault(k,v){return false}}
  return true
 case []any:
  y,ok:=b.([]any);if !ok||len(x)!=len(y){return false};for i,v:=range x{if !compareOTLPValue(v,y[i]){return false}};return true
 default:return reflect.DeepEqual(a,b)
 }
}
func otlpDefault(k string,v any)bool{
 switch k{
 case "status":m,ok:=v.(map[string]any);if !ok{return false};for key,value:=range m{if key=="code"&&value==float64(0)||key=="message"&&value==""{continue};return false};return true
 case "schemaUrl","traceState","parentSpanId","severityText","description":return v==""
 case "droppedAttributesCount","droppedEventsCount","droppedLinksCount","flags":return v==float64(0)
 case "observedTimeUnixNano","startTimeUnixNano":return v=="0"
 case "events","links","attributes","exemplars":a,ok:=v.([]any);return ok&&len(a)==0
 }
 return false
}
