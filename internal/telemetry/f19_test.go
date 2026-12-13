package telemetry
import(
 "context"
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

func TestF19MCPReceiptCorrelation(t *testing.T){
 b:=New(32,time.Minute);now:=time.Now()
 raw:="0123456789abcdef0123456789abcdef"
 ctx:=WithMCPCorrelation(context.Background(),raw)
 b.RecordContext(ctx,"a","rec_123","policy","allow",now,now)
 b.RecordContext(ctx,"a","rec_123","connector","completed",now,now)
 b.Record("a","rec_123","approval","approved",now,now)
 b.RecordContext(ctx,"a","rec_456","execution","completed",now,now)
 b.RecordContext(ctx,"b","rec_123","execution","completed",now,now)
 b.RecordContext(WithMCPCorrelation(context.Background(),"fixture@example.invalid"),"a","rec_789","execution","completed",now,now)
 a:=b.Snapshot("a",now);other:=b.Snapshot("b",now)
 if len(a)!=5||len(other)!=1||a[0].TraceID!=a[1].TraceID||a[0].TraceID!=a[2].TraceID||a[0].TraceID==other[0].TraceID||a[0].MCPLink==""||a[0].MCPLink!=a[3].MCPLink||a[0].MCPLink==other[0].MCPLink||a[4].MCPLink!=""{t.Fatal("correlation not isolated")}
 output,_:=json.Marshal(Export(a));if strings.Contains(string(output),raw)||strings.Contains(string(output),"fixture@example.invalid"){t.Fatal("raw correlation exported")}
}

func TestF19NoisyNeighbourRetention(t *testing.T){
 b:=New(32,time.Minute);now:=time.Now()
 b.Record("quiet","rec_1","execution","completed",now,now)
 for i:=0;i<100;i++{b.Record("noisy","rec_2","execution","completed",now,now)}
 if len(b.Snapshot("quiet",now))!=1{t.Fatal("noisy app evicted quiet app")}
 if len(b.Snapshot("noisy",now))>24{t.Fatal("per-app retention exceeded")}
 for i:=0;i<100;i++{b.Record("noisy","rec_2","execution","completed",now,now)}
 if len(b.Snapshot("",now))>32{t.Fatal("global retention exceeded")}
}
