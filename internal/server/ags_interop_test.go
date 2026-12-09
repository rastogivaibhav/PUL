package server

import (
 "bytes"
 "encoding/base64"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "os/exec"
 "path/filepath"
 "testing"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/store"
)

// This executes the pinned Python AGS signer, not a Go recreation of its claims.
func TestAGSInteroperability(t *testing.T) {
 if os.Getenv("PUL_TEST_AGS_INTEROP")!="1"{t.Skip("run via cross-language contract CI")}
 cmd:=exec.Command("python3","testdata/ags/generate.py")
 raw,err:=cmd.Output();if err!=nil{t.Fatal(err)}
 var fixture struct{Public string `json:"public"`;Body string `json:"body"`;Grant string `json:"grant"`}
 if err=json.Unmarshal(raw,&fixture);err!=nil{t.Fatal(err)}
 body,err:=base64.RawURLEncoding.DecodeString(fixture.Body);if err!=nil{t.Fatal(err)}
 t.Setenv("PUL_AGS_ED25519_PUBLIC_KEY",fixture.Public)
 t.Setenv("PUL_AGS_TENANT","tenant");t.Setenv("PUL_AGS_BANKING_APP","bank-app");t.Setenv("PUL_AGS_BANKING_AGENT","bank-agent")
 st,err:=store.New(filepath.Join(t.TempDir(),"state.json"));if err!=nil{t.Fatal(err)}
 token:=model.GenerateToken()
 if err=st.UpsertApp(model.App{ID:"bank-app",Status:"active",TokenHash:model.HashToken(token),AllowedOperations:[]string{"banking.starling.accounts"}});err!=nil{t.Fatal(err)}
 probe:=&bankingProbe{};s:=New(st,connector.NewRegistry(probe))
 call:=func(body []byte,grant string)int{r:=httptest.NewRequest(http.MethodPost,"/v1/execute",bytes.NewReader(body));r.Header.Set("Authorization","Bearer "+token);r.Header.Set("X-AGS-Execution-Grant",grant);w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,r);return w.Code}
 if got:=call(body,"");got!=403{t.Fatalf("unsigned: %d",got)}
 if got:=call(append(append([]byte{},body...),byte(' ')),fixture.Grant);got!=403{t.Fatalf("tampered: %d",got)}
 if got:=call(body,fixture.Grant);got!=200{t.Fatalf("Python signed request: %d",got)}
 if got:=call(body,fixture.Grant);got!=409{t.Fatalf("replay: %d",got)}
 if probe.calls!=1{t.Fatalf("provider called %d times",probe.calls)}
 found:=false;for _,r:=range st.ListReceipts(){if r.PolicyReason=="AGS PERMIT decision ags-python-decision"&&r.ExecutionStatus==model.ExecCompleted{found=true}}
 if !found{t.Fatal("missing correlated execution receipt")}
}
