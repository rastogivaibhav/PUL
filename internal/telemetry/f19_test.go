package telemetry
import(
 "encoding/json"
 "strings"
 "sync"
 "testing"
 "time"
)
func TestF19BoundedTelemetry(t *testing.T){
 now:=time.Now()
 b:=New(4,time.Minute)
 for i:=0;i<10;i++{b.Record("a","rec_123","execution","completed",now,now.Add(time.Millisecond))}
 b.Record("b","rec_456","connector","failed",now,now.Add(time.Millisecond))
 b.Record("a","fixture@example.invalid","fixture-provider-secret","fixture-input-secret",now,now.Add(time.Millisecond))
 a:=b.Snapshot("a",now.Add(time.Second));raw,_:=json.Marshal(a)
 if len(a)!=3||strings.Contains(string(raw),"rec_123")||strings.Contains(string(raw),"fixture")||strings.Contains(string(raw),"rec_456"){t.Fatal("bounded projection or scope failed")}
 if len(b.Snapshot("b",now.Add(time.Second)))!=1{t.Fatal("wrong foreign scope")}
 if len(b.Snapshot("",now.Add(2*time.Minute)))!=0{t.Fatal("retention failed")}
 var wg sync.WaitGroup
 for i:=0;i<32;i++{wg.Add(1);go func(){defer wg.Done();b.Record("a","rec_123","execution","completed",now,now.Add(time.Millisecond));_ = b.Snapshot("a",now)}()}
 wg.Wait();if len(b.Snapshot("a",now))>4{t.Fatal("concurrent retention exceeded")}
}
