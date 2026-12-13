package server
import(
 "encoding/json"
 "strings"
 "testing"
)
func TestF19TelemetryScopeAndGovernance(t *testing.T){
 h:=f07Setup(t,"sqlite");h.handler=h.s.Handler()
 r:=h.run(t,"read","fixture-idempotency-secret",200)
 h.run(t,"deny","denied",403)
 path:="/v1/telemetry"
 w:=h.call("GET",path,"","a");if w.Code!=200{t.Fatal("telemetry unavailable",w.Code)}
 noFixtureLeak(t,w.Body.String())
 if strings.Contains(w.Body.String(),r.ReceiptID){t.Fatal("raw receipt id exported")}
 var a struct{Traces json.RawMessage `json:"traces"`;Metrics json.RawMessage `json:"metrics"`;Logs json.RawMessage `json:"logs"`;Count int `json:"count"`}
 if json.Unmarshal(w.Body.Bytes(),&a)!=nil||a.Count<2||!strings.Contains(string(a.Traces),"resourceSpans")||!strings.Contains(string(a.Metrics),"resourceMetrics")||!strings.Contains(string(a.Logs),"resourceLogs"){t.Fatal("missing telemetry signals")}
 w=h.call("GET",path,"","b");if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&a)!=nil||a.Count!=0{t.Fatal("foreign telemetry")}
 if w=h.call("GET",path+"?app=a","","b");w.Code!=401{t.Fatal("scope forgery")}
 if h.c.calls.Load()!=1{t.Fatal("governance altered")}
}
