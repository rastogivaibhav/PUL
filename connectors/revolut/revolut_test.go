package revolut
import("context";"io";"net/http";"strings";"testing";"github.com/vaibhav/pul/internal/model";"github.com/vaibhav/pul/internal/secret")
type transport func(*http.Request)(*http.Response,error)
func(t transport)RoundTrip(r *http.Request)(*http.Response,error){return t(r)}
func TestRevolutSandboxRead(t *testing.T){
 t.Setenv("PUL_CONNECTOR_REVOLUT_TOKEN","fixture-token")
 p:=New(secret.EnvStore{Prefix:"PUL_"})
 const id="00000000-0000-4000-8000-000000000001"
 const acct=`{"id":"00000000-0000-4000-8000-000000000001","currency":"GBP","balance":100}`
 calls:=0
 p.client.Transport=transport(func(r *http.Request)(*http.Response,error){
 calls++;if r.URL.Host!="sandbox-b2b.revolut.com"||r.Method!="GET"||r.Header.Get("Authorization")!="Bearer fixture-token"{t.Fatal("unexpected provider request")}
 body:=acct;if r.URL.Path=="/api/1.0/accounts"{body="["+acct+"]"}
 return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(body)),Header:make(http.Header)},nil
 })
 for _,r:=range []model.ExecutionRequest{{Operation:"banking.revolut.accounts"},{Operation:"banking.revolut.balance",Input:map[string]any{"account_id":id}}}{
 out,e:=p.Execute(context.Background(),r);if e!=nil||out["responseSha256"]==nil||out["provider"]!="revolut"{t.Fatalf("read failed: %v",e)}
 }
 for _,r:=range []model.ExecutionRequest{{Operation:"banking.revolut.payment"},{Operation:"banking.revolut.balance",Input:map[string]any{"account_id":"../x"}},{Operation:"banking.revolut.accounts",Input:map[string]any{"url":"https://b2b.revolut.com"}}}{
 if _,e:=p.Execute(context.Background(),r);e==nil{t.Fatal("unsafe request accepted")}
 }
 if calls!=2{t.Fatal("unexpected provider calls")}
 t.Setenv("PUL_CONNECTOR_REVOLUT_TOKEN","");if _,e:=p.Execute(context.Background(),model.ExecutionRequest{Operation:"banking.revolut.accounts"});e==nil{t.Fatal("missing credentials accepted")}
}
