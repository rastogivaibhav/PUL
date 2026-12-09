package starling
import("context";"io";"net/http";"strings";"testing";"github.com/vaibhav/pul/internal/model";"github.com/vaibhav/pul/internal/secret")
type transport func(*http.Request)(*http.Response,error)
func(t transport) RoundTrip(r *http.Request)(*http.Response,error){return t(r)}
func TestSandboxReads(t *testing.T){
 t.Setenv("PUL_CONNECTOR_STARLING_TOKEN","fixture-token")
 p:=New(secret.EnvStore{Prefix:"PUL_"})
 calls:=0
 p.client.Transport=transport(func(r *http.Request)(*http.Response,error){
 calls++
 if r.URL.Host!="api-sandbox.starlingbank.com"||r.Method!="GET"||r.Header.Get("Authorization")!="Bearer fixture-token"{t.Fatal("bad outbound request")}
 body:="{\"accounts\":[]}"
 if strings.HasSuffix(r.URL.Path,"/balance"){body="{\"clearedBalance\":{}}"}
 if strings.HasSuffix(r.URL.Path,"/transactions-between"){body="{\"feedItems\":[]}"}
 return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(body)),Header:make(http.Header)},nil
 })
 id:="00000000-0000-4000-8000-000000000001"
 for _,req:=range []model.ExecutionRequest{{Operation:"banking.starling.accounts"},{Operation:"banking.starling.balance",Input:map[string]any{"account_uid":id}},{Operation:"banking.starling.transactions",Input:map[string]any{"account_uid":id,"category_uid":id,"from":"2026-12-01T00:00:00Z","to":"2026-12-02T00:00:00Z"}}}{
 out,err:=p.Execute(context.Background(),req);if err!=nil||out["mode"]!="provider_sandbox"||out["responseSha256"]==nil{t.Fatalf("bad result: %v",err)}
 }
 for _,req:=range []model.ExecutionRequest{{Operation:"banking.starling.payment"},{Operation:"banking.starling.balance",Input:map[string]any{"account_uid":"../x"}},{Operation:"banking.starling.accounts",Input:map[string]any{"url":"https://api.starlingbank.com"}}}{
 if _,err:=p.Execute(context.Background(),req);err==nil{t.Fatal("unsafe request accepted")}
 }
 if calls!=3{t.Fatalf("unexpected call count %d",calls)}
 t.Setenv("PUL_CONNECTOR_STARLING_TOKEN","")
 if _,err:=p.Execute(context.Background(),model.ExecutionRequest{Operation:"banking.starling.accounts"});err==nil{t.Fatal("missing token accepted")}
 if calls!=3{t.Fatal("called provider without token")}
}
func TestProviderErrors(t *testing.T){
 t.Setenv("PUL_CONNECTOR_STARLING_TOKEN","fixture-token")
 p:=New(secret.EnvStore{Prefix:"PUL_"})
 for _,code:=range []int{302,401,403,429,500}{
 p.client.Transport=transport(func(r *http.Request)(*http.Response,error){return &http.Response{StatusCode:code,Body:io.NopCloser(strings.NewReader("{}")),Header:make(http.Header)},nil})
 if _,err:=p.Execute(context.Background(),model.ExecutionRequest{Operation:"banking.starling.accounts"});err==nil{t.Fatalf("accepted HTTP %d",code)}
 }
}
