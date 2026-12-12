package server
import(
 "context"
 "encoding/json"
 "net/http/httptest"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
 "time"
 "github.com/vaibhav/pul/internal/model"
)
func TestF14ExtensionClientSharesRuntimeReceipt(t *testing.T){
 if os.Getenv("PUL_F14_CLIENT_TEST")!="true"{t.Skip("extension client build exercised in dedicated F14 job")}
 h:=f05Setup(t,true);app,_:=h.st.GetApp("a");token:=model.GenerateToken();app.TokenHash=model.HashToken(token);if err:=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 srv:=httptest.NewServer(h.s.Handler());defer srv.Close()
 path,err:=filepath.Abs("../../extensions/vscode/tests/runtime.cjs");if err!=nil{t.Fatal(err)}
 run:=func(args ...string)model.ExecutionResult{
  ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
  cmd:=exec.CommandContext(ctx,"node",append([]string{path},args...)...);cmd.Env=append(os.Environ(),"F14_TEST_URL="+srv.URL,"F14_TEST_TOKEN="+token)
  raw,err:=cmd.Output();if err!=nil{t.Fatal("extension fixture client failed")}
  var result model.ExecutionResult;if json.Unmarshal(raw,&result)!=nil{t.Fatal("invalid result")};return result
 }
 pending:=run("pending")
 if pending.Status!=model.ExecApprovalRequired||pending.ReceiptID==""||pending.ApprovalID==""||h.calls.Load()!=0{t.Fatal("extension dispatched before approval")}
 if w:=h.decide(pending.ApprovalID,"approve","{}","admin");w.Code!=200{t.Fatal("separate operator approval failed")}
 observed:=run("refresh",pending.ReceiptID)
 if observed.Status!=model.ExecCompleted||observed.ProviderEffect!="confirmed_success"||h.calls.Load()!=1{t.Fatal("wrong shared receipt or duplicate dispatch")}
 rec,ok:=h.st.GetReceipt(pending.ReceiptID);if !ok||rec.ExecutionStatus!=observed.Status{t.Fatal("extension result not backed by shared receipt")}
}
