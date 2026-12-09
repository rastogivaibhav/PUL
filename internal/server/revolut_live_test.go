package server
import("bytes";"encoding/base64";"encoding/json";"net/http";"net/http/httptest";"os";"os/exec";"path/filepath";"testing";"github.com/vaibhav/pul/connectors/revolut";"github.com/vaibhav/pul/internal/connector";"github.com/vaibhav/pul/internal/model";"github.com/vaibhav/pul/internal/secret";"github.com/vaibhav/pul/internal/store")
func TestRevolutLiveSandboxRead(t *testing.T){
 if os.Getenv("PUL_TEST_REVOLUT_LIVE")!="1"{t.Skip("explicit sandbox smoke only")}
 if os.Getenv("PUL_CONNECTOR_REVOLUT_TOKEN")==""{t.Fatal("PUL_CONNECTOR_REVOLUT_TOKEN not configured")}
 if os.Getenv("PUL_CONNECTOR_REVOLUT_SIGNING_KEY")==""{t.Fatal("PUL_CONNECTOR_REVOLUT_SIGNING_KEY not configured")}
 raw,e:=exec.Command("python3","testdata/ags/generate.py").Output();if e!=nil{t.Fatal("fixture signing failed")}
 var f struct{Public string `json:"public"`;Body string `json:"body"`;Grant string `json:"grant"`}
 if json.Unmarshal(raw,&f)!=nil{t.Fatal("fixture invalid")}
 body,e:=base64.RawURLEncoding.DecodeString(f.Body);if e!=nil{t.Fatal("fixture body invalid")}
 t.Setenv("PUL_AGS_ED25519_PUBLIC_KEY",f.Public);t.Setenv("PUL_AGS_TENANT","tenant");t.Setenv("PUL_AGS_BANKING_APP","bank-app");t.Setenv("PUL_AGS_BANKING_AGENT","bank-agent")
 st,e:=store.New(filepath.Join(t.TempDir(),"state.json"));if e!=nil{t.Fatal(e)}
 token:=model.GenerateToken()
 if e=st.UpsertApp(model.App{ID:"bank-app",Status:"active",TokenHash:model.HashToken(token),AllowedOperations:[]string{"banking.revolut.accounts"}});e!=nil{t.Fatal(e)}
 s:=New(st,connector.NewRegistry(revolut.New(secret.EnvStore{Prefix:"PUL_"})))
 r:=httptest.NewRequest(http.MethodPost,"/v1/execute",bytes.NewReader(body));r.Header.Set("Authorization","Bearer "+token);r.Header.Set("X-AGS-Execution-Grant",f.Grant)
 w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,r)
 var result model.ExecutionResult
 if json.Unmarshal(w.Body.Bytes(),&result)!=nil{t.Fatal("invalid PUL response")}
 if w.Code!=200{t.Fatalf("sandbox read failed: HTTP %d; %s",w.Code,result.Error)}
 if result.Status!=model.ExecCompleted||result.Output["provider"]!="revolut"||result.Output["mode"]!="provider_sandbox"||result.Output["requestSigning"]!="ed25519"||result.Output["responseSha256"]==nil{t.Fatal("provider evidence missing")}
 receipt,ok:=st.GetReceipt(result.ReceiptID);if !ok||receipt.ExecutionStatus!=model.ExecCompleted||receipt.PolicyReason!="AGS PERMIT decision ags-python-decision"{t.Fatal("correlated receipt missing")}
 t.Log("Revolut Business Sandbox GET /accounts completed through PUL with fixture AGS grant, Revolut Ed25519 request signature and correlated receipt; account data withheld")
}
