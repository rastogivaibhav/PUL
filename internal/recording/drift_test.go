package recording
import("testing";"errors";"context";"github.com/vaibhav/pul/internal/connector")
func TestF17DriftAndTypedFailure(t *testing.T){
 base:=[]byte(`{"type":"object","properties":{"count":{"type":"integer"}},"required":["count"]}`)
 for _,x:=range []struct{raw string;breaking,additive bool}{
 {`{"type":"object","properties":{"count":{"type":"integer"}},"required":["count"]}`,false,false},
 {`{"type":"object","properties":{"count":{"type":"integer"},"extra":{"type":"string"}},"required":["count"]}`,false,true},
 {`{"type":"object","properties":{"count":{"type":"string"}},"required":["count"]}`,true,false},
 {`{"type":"object","properties":{},"required":[]}`,true,false},
 }{r,e:=CompareSchemas(base,[]byte(x.raw));if e!=nil||r.Breaking!=x.breaking||r.Additive!=x.additive{t.Fatal("drift mismatch",r,e)}}
 for _,x:=range []struct{e error;want string}{{context.DeadlineExceeded,"timeout"},{connector.HTTPError("github",429),"rate_limited"},{connector.HTTPError("github",503),"provider_error"},{connector.TransportError("github"),""},{errors.New("timeout"),""},{connector.HTTPError("github",401),""}}{if ClassifyFailure(x.e)!=x.want{t.Fatal("classification mismatch")}}
}
