package pulclient
import("context";"net/http";"net/http/httptest";"strings";"sync/atomic";"testing")
func TestF16UnknownAndUncertainNoRetry(t *testing.T){
 var calls atomic.Int32;token:="pul_"+strings.Repeat("a",64)
 s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+token||r.Header.Get("X-PUL-App")!="a"||r.Header.Get("X-PUL-Admin-Token")!=""{t.Error("wrong auth")}
  if calls.Add(1)==1{w.WriteHeader(503);w.Write([]byte(`{"status":"uncertain","providerEffect":"attempted_unknown","receiptId":"rec_1"}`));return}
  w.Write([]byte(`{"status":"future_state","receiptId":"rec_1"}`))
 }));defer s.Close()
 c,err:=New(s.URL,"a",token);if err!=nil{t.Fatal(err)}
 r,err:=c.Execute(context.Background(),"repo.github.create_issue","github:work",map[string]any{"title":"fixture"},"k");if err!=nil||r.Status!="uncertain"||r.Confirmed()||calls.Load()!=1{t.Fatal("uncertain write retried or misclassified")}
 r,err=c.Execution(context.Background(),"rec_1");if err!=nil||r.Status!="unknown"||r.RawStatus!="future_state"||r.Confirmed(){t.Fatal("unknown status misclassified")}
}
