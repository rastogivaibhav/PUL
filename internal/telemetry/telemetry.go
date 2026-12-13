// Package telemetry provides a bounded, local-only OTLP JSON snapshot.
// It never accepts arbitrary attributes, raw inputs, provider bodies or errors.
package telemetry
import(
 "crypto/sha256"
 "encoding/hex"
 "fmt"
 "regexp"
 "strconv"
 "sync"
 "time"
)
var receiptID=regexp.MustCompile("^rec_[0-9]{1,20}$")
type Event struct{
 TraceID string `json:"traceId"`
 SpanID string `json:"spanId"`
 Stage string `json:"stage"`
 Outcome string `json:"outcome"`
 Start time.Time `json:"start"`
 End time.Time `json:"end"`
 principal [32]byte
}
type Buffer struct{mu sync.Mutex;events []Event;capacity int;ttl time.Duration;seq uint64;nonce [32]byte}
func New(capacity int,ttl time.Duration)*Buffer{
 if capacity<1||capacity>4096{capacity=1024};if ttl<=0||ttl>time.Hour{ttl=15*time.Minute}
 return &Buffer{capacity:capacity,ttl:ttl,nonce:sha256.Sum256([]byte(fmt.Sprintf("%d",time.Now().UnixNano())))}
}
func principal(app string)[32]byte{return sha256.Sum256([]byte("pul-telemetry-app-v1\x00"+app))}
func allowed(v string,choices ...string)bool{for _,c:=range choices{if v==c{return true}};return false}
func(b *Buffer) Record(app,id,stage,outcome string,start,end time.Time){
 if b==nil||app==""||len(app)>128||!receiptID.MatchString(id)||!allowed(stage,"execution","policy","approval","connector")||
 !allowed(outcome,"completed","failed","approval_required","rejected","expired","cancelled","in_progress","uncertain","simulated","allow","deny","approved","pending")||start.IsZero()||end.Before(start){return}
 b.mu.Lock();defer b.mu.Unlock()
 b.prune(end)
 p:=principal(app);trace:=sha256.Sum256([]byte("pul-telemetry-trace-v1\x00"+hex.EncodeToString(p[:])+"\x00"+id));b.seq++
 span:=sha256.Sum256([]byte(fmt.Sprintf("%x:%d",b.nonce,b.seq)))
 e:=Event{TraceID:hex.EncodeToString(trace[:16]),SpanID:hex.EncodeToString(span[:8]),Stage:stage,Outcome:outcome,Start:start.UTC(),End:end.UTC(),principal:p}
 if len(b.events)==b.capacity{copy(b.events,b.events[1:]);b.events[len(b.events)-1]=e}else{b.events=append(b.events,e)}
}
func(b *Buffer) prune(now time.Time){
 keep:=b.events[:0];for _,e:=range b.events{if e.End.After(now.Add(-b.ttl)){keep=append(keep,e)}}
 clear(b.events[len(keep):]);b.events=keep
}
func(b *Buffer) Snapshot(app string,now time.Time)[]Event{
 if b==nil{return []Event{}}
 b.mu.Lock();defer b.mu.Unlock();b.prune(now);p:=principal(app);out:=[]Event{}
 for _,e:=range b.events{if app==""||e.principal==p{out=append(out,e)}}
 return out
}
func ns(t time.Time)string{return strconv.FormatInt(t.UnixNano(),10)}
func attr(key,value string)map[string]any{return map[string]any{"key":key,"value":map[string]any{"stringValue":value}}}
func attrs(e Event)[]map[string]any{return []map[string]any{attr("pul.stage",e.Stage),attr("pul.outcome",e.Outcome)}}
// Each signal is an OTLP/HTTP JSON export request object. Export is pull-only,
// with no collector, background network I/O or untrusted context propagation.
func Export(events []Event)map[string]any{
 spans:=[]any{};logs:=[]any{};points:=[]any{}
 for _,e:=range events{
  spans=append(spans,map[string]any{"traceId":e.TraceID,"spanId":e.SpanID,"name":"pul."+e.Stage,"kind":1,"startTimeUnixNano":ns(e.Start),"endTimeUnixNano":ns(e.End),"attributes":attrs(e)})
  logs=append(logs,map[string]any{"timeUnixNano":ns(e.End),"traceId":e.TraceID,"spanId":e.SpanID,"severityNumber":9,"body":map[string]any{"stringValue":"pul."+e.Stage},"attributes":attrs(e)})
  points=append(points,map[string]any{"timeUnixNano":ns(e.End),"asDouble":float64(e.End.Sub(e.Start))/float64(time.Millisecond),"attributes":attrs(e)})
 }
 resource:=map[string]any{"attributes":[]any{attr("service.name","pul")}}
 scope:=map[string]any{"name":"pul.local.telemetry","version":"1"}
 traces:=map[string]any{"resourceSpans":[]any{map[string]any{"resource":resource,"scopeSpans":[]any{map[string]any{"scope":scope,"spans":spans}}}}}
 metrics:=map[string]any{"resourceMetrics":[]any{map[string]any{"resource":resource,"scopeMetrics":[]any{map[string]any{"scope":scope,"metrics":[]any{map[string]any{"name":"pul.stage.duration","unit":"ms","gauge":map[string]any{"dataPoints":points}}}}}}}}
 logging:=map[string]any{"resourceLogs":[]any{map[string]any{"resource":resource,"scopeLogs":[]any{map[string]any{"scope":scope,"logRecords":logs}}}}}
 return map[string]any{"count":len(events),"traces":traces,"metrics":metrics,"logs":logging}
}
