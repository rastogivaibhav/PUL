package server

import (
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "testing"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/store"
)

type bankingProbe struct {calls int}
func (*bankingProbe) Provider() string{return "starling"}
func (*bankingProbe) Operations() []model.Operation{return []model.Operation{{Name:"banking.starling.accounts",Provider:"starling",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone}}}
func (*bankingProbe) Health(context.Context)error{return nil}
func(p *bankingProbe) Execute(context.Context,model.ExecutionRequest)(map[string]any,error){p.calls++;return map[string]any{"mode":"provider_sandbox"},nil}

func TestStarlingRequiresAGSGate(t *testing.T){
 t.Setenv("PUL_AGS_URL","")
 t.Setenv("PUL_AGS_API_KEY","")
 t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS","false")
 st,err:=store.New(filepath.Join(t.TempDir(),"state.json"));if err!=nil{t.Fatal(err)}
 token:=model.GenerateToken()
 if err=st.UpsertApp(model.App{ID:"bank-app",Status:"active",TokenHash:model.HashToken(token),AllowedOperations:[]string{"banking.starling.accounts"}});err!=nil{t.Fatal(err)}
 probe:=&bankingProbe{}
 s:=New(st,connector.NewRegistry(probe))
 body,_:=json.Marshal(model.ExecutionRequest{Operation:"banking.starling.accounts",Caller:model.Caller{App:"bank-app",Agent:"bank-agent"}})
 for _,path:=range []string{"/v1/execute","/v1/mcp/call"}{
 b:=body
 if path=="/v1/mcp/call"{b=[]byte(`{"tool":"banking_starling_accounts","input":{},"caller":{"app":"bank-app","agent":"bank-agent"}}`)}
 r:=httptest.NewRequest(http.MethodPost,path,bytes.NewReader(b));r.Header.Set("Authorization","Bearer "+token)
 w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,r)
 if w.Code!=403{t.Fatalf("%s: expected 403, got %d: %s",path,w.Code,w.Body.String())}
 }
 if probe.calls!=0{t.Fatal("provider called without AGS")}
 receipts:=st.ListReceipts()
 if len(receipts)!=2{t.Fatalf("expected two denial receipts, got %d",len(receipts))}
 for _,r:=range receipts{if r.PolicyDecision!="deny"||r.ExecutionStatus!=model.ExecFailed{t.Fatal("incorrect denial receipt")}}
}
