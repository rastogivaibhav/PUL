package server

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "time"
 "github.com/vaibhav/pul/internal/agsgate"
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
 for _,path:=range []string{"/v1/execute","/mcp/call"}{
 b:=body
 if path=="/mcp/call"{b=[]byte(`{"tool":"banking_starling_accounts","input":{},"caller":{"app":"bank-app","agent":"bank-agent"}}`)}
 r:=httptest.NewRequest(http.MethodPost,path,bytes.NewReader(b));r.Header.Set("Authorization","Bearer "+token)
 w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,r)
 if w.Code!=403{t.Fatalf("%s: expected 403, got %d: %s",path,w.Code,w.Body.String())}
 }
 if probe.calls!=0{t.Fatal("provider called without AGS")}
 receipts:=st.ListReceipts()
 if len(receipts)!=2{t.Fatalf("expected two denial receipts, got %d",len(receipts))}
 for _,r:=range receipts{if r.PolicyDecision!="deny"||r.ExecutionStatus!=model.ExecFailed{t.Fatal("incorrect denial receipt")}}
}

func TestSignedStarlingExecutionRejectsReplay(t *testing.T){
 pub,priv,_:=ed25519.GenerateKey(rand.Reader)
 enc:=base64.RawURLEncoding
 t.Setenv("PUL_AGS_ED25519_PUBLIC_KEY",enc.EncodeToString(pub))
 t.Setenv("PUL_AGS_TENANT","tenant")
 t.Setenv("PUL_AGS_BANKING_APP","bank-app")
 t.Setenv("PUL_AGS_BANKING_AGENT","bank-agent")
 st,err:=store.New(filepath.Join(t.TempDir(),"state.json"));if err!=nil{t.Fatal(err)}
 token:=model.GenerateToken()
 if err=st.UpsertApp(model.App{ID:"bank-app",Status:"active",TokenHash:model.HashToken(token),AllowedOperations:[]string{"banking.starling.accounts"}});err!=nil{t.Fatal(err)}
 probe:=&bankingProbe{}
 s:=New(st,connector.NewRegistry(probe))
 req:=model.ExecutionRequest{Operation:"banking.starling.accounts",Caller:model.Caller{App:"bank-app",Agent:"bank-agent"},IdempotencyKey:"unique-grant"}
 body,_:=json.Marshal(req);h:=sha256.Sum256(body);now:=time.Now().Unix()
 claims:=agsgate.Claims{Issuer:"ags-sovereign",Audience:"pul-starling-sandbox-v1",Tenant:"tenant",App:"bank-app",Agent:"bank-agent",Operation:req.Operation,DecisionID:"d1",Verdict:"PERMIT",Nonce:req.IdempotencyKey,BodySHA256:hex.EncodeToString(h[:]),IssuedAt:now,ExpiresAt:now+30}
 payload,_:=json.Marshal(claims);grant:=enc.EncodeToString(payload)+"."+enc.EncodeToString(ed25519.Sign(priv,payload))
 call:=func(b []byte,g string)int{
 r:=httptest.NewRequest(http.MethodPost,"/v1/execute",bytes.NewReader(b));r.Header.Set("Authorization","Bearer "+token);r.Header.Set("X-AGS-Execution-Grant",g)
 w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,r);return w.Code
 }
 if got:=call(body,"");got!=403{t.Fatalf("unsigned got %d",got)}
 if got:=call(append(append([]byte{},body...),byte(' ')),grant);got!=403{t.Fatalf("tampered got %d",got)}
 if got:=call(body,grant);got!=200{t.Fatalf("signed got %d",got)}
 if got:=call(body,"");got!=403{t.Fatalf("unsigned post-execution got %d",got)}
 if got:=call(body,grant);got!=409{t.Fatalf("replay got %d",got)}
 if probe.calls!=1{t.Fatalf("expected one provider execution, got %d",probe.calls)}
 found:=false
 for _,rec:=range st.ListReceipts(){if rec.PolicyReason=="AGS PERMIT decision d1"&&rec.ExecutionStatus==model.ExecCompleted{found=true}}
 if !found{t.Fatal("missing correlated receipt")}
}
