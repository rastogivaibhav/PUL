package server

import (
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/base64"
 "encoding/json"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/federation"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
)

func TestF21ReceiverUsesDurableLocalApprovalAndTrust(t *testing.T){
 h:=f05Setup(t,true)
 ctx:=context.Background()
 now:=time.Now().UTC()
 apub,akey,_:=ed25519.GenerateKey(rand.Reader)
 bpub,bkey,_:=ed25519.GenerateKey(rand.Reader)
 op,ok:=findOp(h.s.reg.Operations(),"repo.github.create_issue");if !ok{t.Fatal("missing fixture operation")}
 aid,bid:=federation.Identity(apub),federation.Identity(bpub)
 pa:=federation.Peer{ID:aid,PublicKey:base64.RawStdEncoding.EncodeToString(apub),Endpoint:"https://source.example.com",Expires:now.Add(time.Hour).Unix(),Exports:[]string{op.Name}}
 pb:=federation.Peer{ID:bid,PublicKey:base64.RawStdEncoding.EncodeToString(bpub),Endpoint:"https://receiver.example.com",Expires:now.Add(time.Hour).Unix()}
 left,e:=federation.New(akey,[]federation.Peer{pb},nil);if e!=nil{t.Fatal(e)}
 right,e:=federation.New(bkey,[]federation.Peer{pa},h.s.reg.Operations());if e!=nil{t.Fatal(e)}
 app:=model.App{ID:"f21-peer-receiver",Status:"active",Environment:"local",TokenHash:model.HashToken("fixture-local-token"),AllowedOperations:[]string{op.Name}}
 if e=h.st.UpsertApp(app);e!=nil{t.Fatal(e)}
 connection:="github:f21-fixture"
 if _,e=h.broker.Create(ctx,connections.Connection{ID:connection,Provider:"github",AppID:app.ID,Environment:app.Environment,Operations:[]string{op.Name}},"fixture-provider");e!=nil{t.Fatal(e)}
 route:=federation.DelegationRoute{Peer:aid,SourceApp:"origin",DestinationApp:app.ID,Operation:op.Name,Contract:model.Digest(op),Connection:connection,Environment:app.Environment}
 vault,e:=secret.NewEncryptedFileStore(filepath.Join(t.TempDir(),"vault.json"));if e!=nil{t.Fatal(e)}
 if e=right.UseRevocations(vault);e!=nil{t.Fatal(e)}
 if e=right.InstallRoutes(vault,[]federation.DelegationRoute{route},now);e!=nil{t.Fatal(e)}
 h.s.EnableFederation(right)
 raw:=json.RawMessage(`{"owner":"Example","repo":"Checkout","title":"fixture"}`)
 claims:=federation.SourceAuthorization{PolicyDigest:model.Digest("policy-fixture"),ApprovalDigest:model.Digest("approval-fixture"),ReceiptDigest:model.Digest("receipt-fixture")}
 sign:=func(intent string,input json.RawMessage)federation.SignedDelegation{
  d,e:=left.SignAuthorizedDelegation(bid,route,intent,input,claims,time.Now());if e!=nil{t.Fatal(e)};return d
 }
 submit:=func(d federation.SignedDelegation,input json.RawMessage,want int)model.ExecutionResult{
  t.Helper();r,code:=h.s.acceptFederated(ctx,d,input)
  if code!=want{t.Fatalf("delegated status=%d want=%d",code,want)};return r
 }
 // Public local callers cannot impersonate the dedicated remote principal.
 request:=model.ExecutionRequest{Caller:model.Caller{App:app.ID},Operation:op.Name,Connection:connection,Input:map[string]any{"owner":"Example","repo":"Checkout","title":"fixture"}}
 b,_:=json.Marshal(request);r:=httptest.NewRequest("POST","/v1/execute",strings.NewReader(string(b)));r.Header.Set("Authorization","Bearer fixture-local-token");w:=httptest.NewRecorder();h.s.Handler().ServeHTTP(w,r)
 if w.Code!=401||h.calls.Load()!=0{t.Fatal("dedicated peer app accepted a local credential")}
 ordinary,e:=left.SignDelegation(bid,route,strings.Repeat("a",64),raw,now);if e!=nil{t.Fatal(e)}
 submit(ordinary,raw,403)
 // A correctly signed source assertion still cannot bypass destination policy.
 app.DeniedOperations=[]string{op.Name};if e=h.st.UpsertApp(app);e!=nil{t.Fatal(e)}
 submit(sign(strings.Repeat("b",64),raw),raw,403)
 app.DeniedOperations=nil;if e=h.st.UpsertApp(app);e!=nil{t.Fatal(e)}
 d:=sign(strings.Repeat("c",64),raw)
 pending:=submit(d,raw,202)
 again:=submit(d,raw,202)
 if pending.ReceiptID==""||pending.ApprovalID==""||again.ReceiptID!=pending.ReceiptID||h.calls.Load()!=0{t.Fatal("duplicate or preapproval dispatch")}
 approval,ok:=h.st.GetApproval(pending.ApprovalID);if !ok||len(approval.FederationProof)==0||approval.Binding()!=approval.RequestDigest{t.Fatal("proof not bound to persisted approval")}
 if w:=h.decide(pending.ApprovalID,"approve","{}","admin");w.Code!=200||h.calls.Load()!=1{t.Fatal("approved receiver failed",w.Code)}
 done:=submit(d,raw,200);if done.ReceiptID!=pending.ReceiptID||h.calls.Load()!=1{t.Fatal("duplicate terminal dispatch")}
 other:=json.RawMessage(`{"owner":"Example","repo":"Checkout","title":"different"}`)
 submit(sign(strings.Repeat("c",64),other),other,409)
 if h.calls.Load()!=1{t.Fatal("changed request dispatched")}
 next:=submit(sign(strings.Repeat("d",64),raw),raw,202)
 if _,e=h.broker.Rotate(ctx,connection,"fixture-replacement",nil);e!=nil{t.Fatal(e)}
 if w:=h.decide(next.ApprovalID,"approve","{}","admin");w.Code!=409||h.calls.Load()!=1{t.Fatal("rotation failed to invalidate delegated approval")}
 next=submit(sign(strings.Repeat("e",64),raw),raw,202)
 revoke:=httptest.NewRequest("POST","/v1/federation/peers/"+aid+"/revoke",strings.NewReader("{}"));revoke.RemoteAddr="127.0.0.1:1234";revoke.Header.Set("X-PUL-Admin-Token","fixture-operator");w=httptest.NewRecorder();h.s.Handler().ServeHTTP(w,revoke)
 if w.Code!=200{t.Fatal("operator revoke failed")}
 if w:=h.decide(next.ApprovalID,"approve","{}","admin");w.Code!=409||h.calls.Load()!=1{t.Fatal("revoked peer approval dispatched")}
 submit(d,raw,403)
}

func TestF21LocalCallCannotReserveFederationIntent(t *testing.T){
 h:=f05Setup(t,false)
 b,_:=json.Marshal(model.ExecutionRequest{Caller:model.Caller{App:"a"},Operation:"repo.github.search_code",Connection:"github:work",IdempotencyKey:"f21-"+strings.Repeat("a",64),Input:map[string]any{"query":"fixture"}})
 w:=h.call("/v1/execute",string(b),"app")
 if w.Code!=403||h.calls.Load()!=0{t.Fatal("public request used reserved intent namespace")}
}
