package main

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "runtime"
 "strings"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/sqlstore"
)
func f09Env(t *testing.T){
 t.Helper();for _,k:=range []string{"PUL_URL","PUL_STORE","PUL_DB_DRIVER","PUL_DB_DSN","PUL_STATE","PUL_SECRET_MODE","PUL_RECEIPT_LIMIT","PUL_ADMIN_TOKEN","PUL_ADMIN_TOKEN_FILE","PUL_APP_TOKEN","PUL_APP_TOKEN_FILE"}{t.Setenv(k,"")}
 dir:=t.TempDir();t.Setenv("PUL_DB_DSN",filepath.Join(dir,"db.sqlite"));t.Setenv("PUL_STATE",filepath.Join(dir,"legacy.json"))
}
func hasCheck(report doctorReport,id,status string)bool{for _,c:=range report.Checks{if c.ID==id&&c.Status==status{return true}};return false}
func TestF09T03DoctorInvalidConfigUnavailableAndCorruptDatabase(t *testing.T){
 f09Env(t)
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){t.Error("invalid configuration must not contact runtime")}));endpoint:=srv.URL;srv.Close()
 t.Setenv("PUL_URL",endpoint);t.Setenv("PUL_STORE","invalid")
 report:=inspectDoctor(context.Background(),endpoint,"","","","")
 if !hasCheck(report,"config","fail")||!hasCheck(report,"runtime","not_run"){t.Fatal("invalid config not detected")}
 t.Setenv("PUL_STORE","")
 report=inspectDoctor(context.Background(),endpoint,"","","","")
 if !hasCheck(report,"runtime","fail")||!hasCheck(report,"store","warn"){t.Fatal("offline uninitialized state not distinguished")}
 path:=os.Getenv("PUL_DB_DSN");if _,err:=os.Stat(path);!os.IsNotExist(err){t.Fatal("doctor created a DB")}
 if err:=os.WriteFile(path,[]byte("not sqlite fixture"),0600);err!=nil{t.Fatal(err)}
 report=inspectDoctor(context.Background(),endpoint,"","","","")
 if !hasCheck(report,"store","fail"){t.Fatal("corrupt database not detected")}
 raw,_:=os.ReadFile(path);if string(raw)!="not sqlite fixture"{t.Fatal("doctor modified database")}
 os.Remove(path);db,err:=sqlstore.Open(context.Background(),"sqlite",path);if err!=nil{t.Fatal(err)};db.Close()
 report=inspectDoctor(context.Background(),endpoint,"","","","")
 if !hasCheck(report,"store","pass"){t.Fatal("valid offline DB not recognized")}
}
func TestF09T03DoctorScopesConnectionWithoutProviderCall(t *testing.T){
 f09Env(t)
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  switch r.URL.Path{case "/ready":if r.Header.Get("Authorization")!=""||r.Header.Get("X-PUL-Admin-Token")!=""{t.Error("liveness received credential")};w.Write([]byte(`{"status":"ready"}`))
  case "/v1/doctor":if r.URL.Query().Get("app")!="a"||r.URL.Query().Get("connection")!="github:work"||r.Header.Get("Authorization")!="Bearer fixture"||r.Header.Get("X-PUL-Admin-Token")!=""{t.Error("doctor scope incorrect")};w.Write([]byte(`{"checks":[{"id":"connection","status":"fail","detail":"credential expired","remediation":"rotate"},{"id":"provider","status":"not_run","detail":"not contacted"}]}`))
  default:t.Error("unexpected provider or runtime call");w.WriteHeader(500)
  }
 }));defer srv.Close();t.Setenv("PUL_URL",srv.URL)
 report:=inspectDoctor(context.Background(),srv.URL,"a","github:work","fixture","fixture-admin")
 if !hasCheck(report,"runtime","pass")||!hasCheck(report,"store","pass")||!hasCheck(report,"connection","fail")||!hasCheck(report,"provider","not_run"){t.Fatal("doctor report wrong")}
}
func TestF09T04ProtectedTokenFilesAndNoAmbientProxy(t *testing.T){
 f09Env(t);path:=filepath.Join(t.TempDir(),"app.token");token:=model.GenerateToken()
 if err:=writeNewToken(path,token);err!=nil{t.Fatal(err)}
 if got,err:=readTokenFile(path);err!=nil||got!=token{t.Fatal("protected token not readable")}
 if err:=writeNewToken(path,model.GenerateToken());err==nil{t.Fatal("token file overwritten")}
 if runtime.GOOS!="windows"{if err:=os.Chmod(path,0644);err!=nil{t.Fatal(err)};if _,err:=readTokenFile(path);err==nil{t.Fatal("public credential file accepted")}}
 client:=localHTTPClient(time.Second)
 if client.Transport.(*http.Transport).Proxy!=nil{t.Fatal("ambient proxy enabled")}
 for _,u:=range []string{"http://example.com:8080","https://127.0.0.1:8080","http://127.0.0.1:99999","http://127.0.0.1:8080?secret=x","http://user@127.0.0.1:8080"}{if _,err:=localProbeURL(u);err==nil{t.Fatal("unsafe runtime endpoint accepted")}}
}
func TestF09T05StrictArgsAndPredictableExecutionExit(t *testing.T){
 for _,args:=range [][]string{{},{"op","--app","a","--bogus","secret"},{"op","--app"},{"op","--app","a","--input","null"},{"op","--app","a","--mode","mock"}}{if _,err:=parseRunArgs(args);err==nil{t.Fatal("invalid arguments accepted")}}
 req,err:=parseRunArgs([]string{"repo.github.search_code","--app","a","--input",`{"query":"fixture"}`});if err!=nil||req.Mode!="live"{t.Fatal("explicit live default missing")}
 cases:=[]struct{status int;result model.ExecutionResult;want int}{
 {200,model.ExecutionResult{Status:model.ExecCompleted,Mode:"live",ProviderEffect:"confirmed_success"},0},
 {400,model.ExecutionResult{Status:model.ExecFailed},2},{403,model.ExecutionResult{Status:model.ExecFailed},3},
 {202,model.ExecutionResult{Status:model.ExecApprovalRequired},4},{503,model.ExecutionResult{Status:model.ExecFailed},5},
 {503,model.ExecutionResult{Status:model.ExecUncertain},6},{507,model.ExecutionResult{Status:model.ExecFailed},7},
 {200,model.ExecutionResult{Status:model.ExecSimulated,Mode:"mock"},5},
 }
 for _,c:=range cases{if got:=executionExit(c.status,c.result,"live");got!=c.want{t.Errorf("exit got %d want %d",got,c.want)}}
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Header.Get("X-PUL-Admin-Token")!=""||r.Header.Get("Authorization")!="Bearer fixture-app"{t.Error("run attached operator credential")};var req model.ExecutionRequest;json.NewDecoder(r.Body).Decode(&req);if req.Mode!="live"{t.Error("not live")};w.WriteHeader(202);json.NewEncoder(w).Encode(model.ExecutionResult{Status:model.ExecApprovalRequired})}));defer srv.Close()
 t.Setenv("PUL_ADMIN_TOKEN","fixture-admin");result,exit:=runLocalExecution(context.Background(),srv.URL,"fixture-app",req);if exit!=4||result.Status!=model.ExecApprovalRequired{t.Fatal("pending result lost")}
 _,exit=runLocalExecution(context.Background(),srv.URL,"",req);if exit!=3{t.Fatal("missing credential did not fail promptly")}
}
func TestF09T05BoundedCredentialPipe(t *testing.T){
 if runtime.GOOS=="windows"{t.Skip("Unix pipe deadline behavior; Windows unsupported deadline fails closed")}
 r,w,err:=os.Pipe();if err!=nil{t.Fatal(err)};defer r.Close();defer w.Close()
 start:=time.Now();_,err=boundedCredentialInput(r,4096)
 if err==nil||time.Since(start)>7*time.Second{t.Fatal("open pipe did not fail within deadline")}
 // Pipe closes normally with a protected token and no prompt.
 r2,w2,err:=os.Pipe();if err!=nil{t.Fatal(err)};defer r2.Close()
 w2.WriteString("fixture-token\n");w2.Close()
 b,err:=boundedCredentialInput(r2,4096);if err!=nil||strings.TrimSpace(string(b))!="fixture-token"{t.Fatal("bounded valid pipe rejected")}
}
