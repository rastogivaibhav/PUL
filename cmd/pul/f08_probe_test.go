package main
import("context";"encoding/json";"net/http";"net/http/httptest";"strings";"sync/atomic";"testing";"github.com/vaibhav/pul/internal/model")
func TestF08T04ProbeBlocksMissingCredentialsAndNonRead(t *testing.T){
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls.Add(1);w.WriteHeader(500)}));defer srv.Close()
 req:=model.ExecutionRequest{Operation:"repo.github.search_code",Caller:model.Caller{App:"fixture"}}
 for _,tc:=range []struct{token string;allow bool;op string;url string}{
 {"",true,req.Operation,srv.URL},{"fixture",false,req.Operation,srv.URL},{"fixture",true,"repo.github.create_issue",srv.URL},{"fixture",true,req.Operation,"http://example.com:80"},
 }{req.Operation=tc.op;report:=runProbe(context.Background(),tc.url,tc.token,req,tc.allow);if report.Status!="BLOCKED"{t.Fatal("unsafe probe not blocked")}}
 if calls.Load()!=0{t.Fatal("blocked probe contacted runtime")}
}
func TestF08T05ProbeRequiresExplicitLiveDurableSuccess(t *testing.T){
 for _,mode:=range []string{"mock","live"}{t.Run(mode,func(t *testing.T){
  srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
   if r.Header.Get("Authorization")!="Bearer fixture-token"||r.Header.Get("X-PUL-Admin-Token")!=""{t.Error("wrong probe auth")}
   var req model.ExecutionRequest;if json.NewDecoder(r.Body).Decode(&req)!=nil||req.Mode!="live"{t.Error("probe not explicitly live")}
   w.Header().Set("Content-Type","application/json")
   json.NewEncoder(w).Encode(model.ExecutionResult{Status:model.ExecCompleted,Mode:mode,ProviderEffect:"confirmed_success",ReceiptID:"rec_123",Output:map[string]any{"mode":mode,"token":"fixture-sensitive-token","responseSha256":strings.Repeat("a",64)}})
  }));defer srv.Close()
  report:=runProbe(context.Background(),srv.URL,"fixture-token",model.ExecutionRequest{Operation:"economics.ons.datasets",Caller:model.Caller{App:"fixture"}},true)
  if mode=="mock"&&report.Status!="FAILED"||mode=="live"&&(report.Status!="OBSERVED"||report.ResponseDigest==""||report.ProviderBodyDigest==""){t.Fatal("bad probe classification")}
  raw,_:=json.Marshal(report);if strings.Contains(string(raw),"fixture-sensitive-token"){t.Fatal("probe leaked provider data")}
 })}
}
