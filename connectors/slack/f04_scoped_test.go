package slack
import("context";"net/http";"net/http/httptest";"sync/atomic";"testing";"github.com/vaibhav/pul/internal/model")
func TestF04ScopedSlackIdentityAndNoFallback(t *testing.T){
 t.Setenv("PUL_CONNECTOR_SLACK_TOKEN","legacy-fixture")
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls.Add(1);if r.Header.Get("Authorization")!="Bearer scoped-fixture"{t.Error("wrong credential");w.WriteHeader(401);return}
  if r.URL.Path=="/auth.test"{w.Write([]byte(`{"ok":true,"team_id":"T1","user_id":"U1","bot_id":"B1"}`));return};w.Write([]byte(`{"ok":true,"ts":"fixture"}`))
 }));defer srv.Close()
 c:=NewScoped("scoped-fixture");c.baseURL=srv.URL;c.client=srv.Client()
 id,_,err:=c.VerifyIdentity(context.Background());if err!=nil||id!="T1:U1:B1"{t.Fatalf("identity mismatch %v",err)}
 req:=model.ExecutionRequest{Operation:"chat.slack.post_message",Input:map[string]any{"channel":"C123","text":"fixture"}}
 if _,err=c.Execute(context.Background(),req);err!=nil{t.Fatal(err)}
 empty:=NewScoped("");empty.baseURL=srv.URL;empty.client=srv.Client()
 if _,err=empty.Execute(context.Background(),req);err==nil{t.Fatal("named credential fell back")}
 if calls.Load()!=2{t.Fatal("unexpected provider calls")}
}
