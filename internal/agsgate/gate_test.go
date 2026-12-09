package agsgate
import("context";"net/http";"net/http/httptest";"testing";"fmt";"github.com/vaibhav/pul/internal/model")
func TestDecisions(t *testing.T){
 for _,tc:=range []struct{body string;code int;allow bool}{{`{"id":"d1","agent_id":"a","verdict":"PERMIT"}`,200,true},{`{"id":"d1","agent_id":"a","verdict":"PERMIT_LOG"}`,200,true},{`{"id":"d1","agent_id":"a","verdict":"DENY"}`,200,false},{`{"id":"d1","agent_id":"a","verdict":"ESCALATE"}`,200,false},{`{"id":"d1","agent_id":"other","verdict":"PERMIT"}`,200,false},{`{"agent_id":"a","verdict":"PERMIT"}`,200,false},{`{}`,503,false}}{
 s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.URL.Path!="/evaluate"||r.Header.Get("X-AGS-KEY")!="test"{t.Error("bad request")};w.WriteHeader(tc.code);fmt.Fprint(w,tc.body)}))
 _,err:=evaluate(context.Background(),s.Client(),s.URL,"test","a",model.ExecutionRequest{Operation:"banking.starling.accounts"})
 s.Close();if (err==nil)!=tc.allow{t.Fatalf("unexpected decision %s: %v",tc.body,err)}
 }
}
func TestMissingConfiguration(t *testing.T){t.Setenv("PUL_AGS_URL","");t.Setenv("PUL_AGS_API_KEY","");if _,err:=Authorize(context.Background(),model.ExecutionRequest{});err==nil{t.Fatal("missing configuration allowed")}}
