package gmail
import("context";"net/http";"net/http/httptest";"sync/atomic";"testing";"github.com/vaibhav/pul/internal/model")
func TestF04ScopedGmailIdentityAndNoFallback(t *testing.T){
 t.Setenv("PUL_CONNECTOR_GMAIL_TOKEN","legacy-fixture")
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls.Add(1);if r.Header.Get("Authorization")!="Bearer scoped-fixture"{t.Error("wrong credential");w.WriteHeader(401);return}
  if r.URL.Path=="/gmail/v1/users/me/profile"{w.Write([]byte(`{"emailAddress":"alice@example.invalid"}`));return};w.Write([]byte(`{"messages":[]}`))
 }));defer srv.Close()
 c:=NewScoped("scoped-fixture");c.baseURL=srv.URL;c.client=srv.Client()
 id,_,err:=c.VerifyIdentity(context.Background());if err!=nil||id!="alice@example.invalid"{t.Fatalf("identity mismatch %v",err)}
 req:=model.ExecutionRequest{Operation:"email.gmail.search",Input:map[string]any{"query":"fixture"}}
 if _,err=c.Execute(context.Background(),req);err!=nil{t.Fatal(err)}
 empty:=NewScoped("");empty.baseURL=srv.URL;empty.client=srv.Client()
 if _,err=empty.Execute(context.Background(),req);err==nil{t.Fatal("named credential fell back")}
 if calls.Load()!=2{t.Fatal("unexpected provider calls")}
}
