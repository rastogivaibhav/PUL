package server

import (
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/base64"
 "encoding/json"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/federation"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
 "github.com/vaibhav/pul/internal/signedevidence"
)

func TestF21SourceAndReceiverIndependentApprovals(t *testing.T){
 source,dest:=f05Setup(t,true),f05Setup(t,true)
 ctx:=context.Background();now:=time.Now()
 apub,akey,_:=ed25519.GenerateKey(rand.Reader);bpub,bkey,_:=ed25519.GenerateKey(rand.Reader)
 spub,skey,_:=ed25519.GenerateKey(rand.Reader);dpub,dkey,_:=ed25519.GenerateKey(rand.Reader)
 ss,_:=signedevidence.NewSigner(skey);ds,_:=signedevidence.NewSigner(dkey)
 source.s.EnableEvidenceSigner(ss);dest.s.EnableEvidenceSigner(ds)
 op,ok:=findOp(source.s.reg.Operations(),"repo.github.create_issue");if !ok{t.Fatal("missing operation")}
 aid,bid:=federation.Identity(apub),federation.Identity(bpub)
 pa:=federation.Peer{ID:aid,PublicKey:base64.RawStdEncoding.EncodeToString(apub),Endpoint:"https://source.example.com",Expires:now.Add(time.Hour).Unix(),Exports:[]string{op.Name}}
 pb:=federation.Peer{ID:bid,PublicKey:base64.RawStdEncoding.EncodeToString(bpub),Endpoint:"https://receiver.example.com",Expires:now.Add(time.Hour).Unix()}
 left,e:=federation.New(akey,[]federation.Peer{pb},source.s.reg.Operations());if e!=nil{t.Fatal(e)}
 right,e:=federation.New(bkey,[]federation.Peer{pa},dest.s.reg.Operations());if e!=nil{t.Fatal(e)}
 remoteApp:=model.App{ID:"f21-peer-source",Environment:"local",Status:"active",AllowedOperations:[]string{op.Name}}
 if e=dest.st.UpsertApp(remoteApp);e!=nil{t.Fatal(e)}
 remoteConn:="github:receiver-fixture"
 if _,e=dest.broker.Create(ctx,connections.Connection{ID:remoteConn,Provider:"github",AppID:remoteApp.ID,Environment:remoteApp.Environment,Operations:[]string{op.Name}},"fixture-destination-provider");e!=nil{t.Fatal(e)}
 route:=federation.DelegationRoute{Peer:aid,SourceApp:"a",DestinationApp:remoteApp.ID,Operation:op.Name,Contract:model.Digest(op),Connection:remoteConn,Environment:"local"}
 localAlias:="github:f21-route-receiver"
 out:=federation.OutboundRoute{To:bid,Route:route,LocalConnection:localAlias,LocalEnvironment:"local"}
 vaultA,e:=secret.NewEncryptedFileStore(filepath.Join(t.TempDir(),"vault-a.json"));if e!=nil{t.Fatal(e)}
 vaultB,e:=secret.NewEncryptedFileStore(filepath.Join(t.TempDir(),"vault-b.json"));if e!=nil{t.Fatal(e)}
 if e=left.InstallOutboundRoutes(vaultA,[]federation.OutboundRoute{out},source.s.reg.Operations(),now);e!=nil{t.Fatal(e)}
 if e=right.InstallRoutes(vaultB,[]federation.DelegationRoute{route},now);e!=nil{t.Fatal(e)}
 source.s.EnableFederation(left);dest.s.EnableFederation(right)
 var pending model.ExecutionResult;var sent int
 // In-process controlled integration transport ONLY: the production TLS
 // listener still cannot dispatch. Simulate loss of the receiver response.
 source.s.federationDeliver=func(ctx context.Context,to string,proof federation.SignedDelegation,raw json.RawMessage)error{
  sent++
  persisted,ok:=source.st.ReceiptForIdempotency("a","outgoing-allowed")
  signed,_:=json.Marshal(proof)
  if !ok||persisted.ExecutionStatus!=model.ExecInProgress||persisted.ProviderEffect!="attempted_unknown"||persisted.FederationDigest!=model.Digest(json.RawMessage(signed))||string(persisted.FederationEnvelope)!=string(signed){t.Fatal("network seam invoked before durable exact source intent")}
  if to!=bid||proof.Payload.Authorization==nil||proof.Payload.Authorization.PolicyDigest!=persisted.PolicyVersion{t.Fatal("source policy assertion missing")}
  if len(persisted.ExecutionAttestation)==0||signedevidence.Verify(persisted.ExecutionAttestation,map[string]ed25519.PublicKey{signedevidence.KeyID(spub):spub})!=nil{t.Fatal("source intent attestation absent")}
  var code int;pending,code=dest.s.acceptFederated(ctx,proof,raw)
  if code!=202||dest.calls.Load()!=0||source.calls.Load()!=0{t.Fatal("receiver approval boundary bypassed")}
  return context.DeadlineExceeded
 }
 submit:=func(key,role string,want int)model.ExecutionResult{
  t.Helper();req:=model.ExecutionRequest{Caller:model.Caller{App:"a"},Operation:op.Name,Connection:localAlias,Environment:"local",Mode:"live",IdempotencyKey:key,Input:map[string]any{"owner":"Example","repo":"Checkout","title":"fixture"}}
  raw,_:=json.Marshal(req);w:=source.call("/v1/execute",string(raw),role);if w.Code!=want{t.Fatalf("source status=%d want=%d",w.Code,want)}
  var result model.ExecutionResult;_ = json.Unmarshal(w.Body.Bytes(),&result);return result
 }
 submit("no-auth","",401)
 app,_:=source.st.GetApp("a");app.DeniedOperations=[]string{op.Name};if e=source.st.UpsertApp(app);e!=nil{t.Fatal(e)}
 submit("source-denied","app",403)
 app.DeniedOperations=nil;if e=source.st.UpsertApp(app);e!=nil{t.Fatal(e)}
 p:=submit("outgoing-allowed","app",202)
 if sent!=0||source.calls.Load()!=0||dest.calls.Load()!=0{t.Fatal("preapproval transmission")}
 if w:=source.decide(p.ApprovalID,"approve","{}","app");w.Code!=401{t.Fatal("source self approval")}
 if w:=source.decide(p.ApprovalID,"approve","{}","admin");w.Code!=503{t.Fatal("source did not preserve uncertain remote outcome",w.Code)}
 if sent!=1||pending.ApprovalID==""||dest.calls.Load()!=0{t.Fatal("destination pending state absent")}
 submit("outgoing-allowed","app",409)
 if sent!=1{t.Fatal("uncertain intent retransmitted")}
 if w:=dest.decide(pending.ApprovalID,"approve","{}","admin");w.Code!=200||dest.calls.Load()!=1||source.calls.Load()!=0{t.Fatal("independent destination approval failed",w.Code)}
 sr,_:=source.st.GetReceipt(p.ReceiptID);dr,_:=dest.st.GetReceipt(pending.ReceiptID)
 if sr.ExecutionStatus!=model.ExecUncertain||dr.ExecutionStatus!=model.ExecCompleted||sr.FederationDigest==""||sr.FederationDigest!=dr.FederationDigest{t.Fatal("cross-runtime linkage missing")}
 for _,x:=range []struct{rec model.Receipt;pub ed25519.PublicKey}{{sr,spub},{dr,dpub}}{
  if signedevidence.Verify(x.rec.ExecutionAttestation,map[string]ed25519.PublicKey{signedevidence.KeyID(x.pub):x.pub})!=nil{t.Fatal("receipt attestation invalid")}
  b,e:=signedevidence.Parse(x.rec.ExecutionAttestation);if e!=nil||b.Receipts[0].Receipt.FederationDigest!=sr.FederationDigest{t.Fatal("attestation not bound to shared delegation")}
 }
 envelope,e:=federation.ParseSignedDelegation(sr.FederationEnvelope);if e!=nil{t.Fatal(e)}
 sourceHistory,e:=signedevidence.InspectHistory(sr.ExecutionHistory);if e!=nil{t.Fatal(e)}
 destHistory,e:=signedevidence.InspectHistory(dr.ExecutionHistory);if e!=nil{t.Fatal(e)}
 trust:=federation.EvidenceTrust{SourceRuntime:apub,DestinationRuntime:bpub,SourceEvidence:spub,DestinationEvidence:dpub}
 report,e:=federation.VerifyLinkedEvidence(envelope,sourceHistory,destHistory,trust,sourceHistory.Head,destHistory.Head)
 if e!=nil||report.SourceStatus!="uncertain"||report.DestinationStatus!="completed"||report.DestinationEffect!="confirmed_success"||report.DelegationDigest!=sr.FederationDigest{t.Fatal("offline verification failed",e)}
 changed:=envelope;changed.Payload.Intent=strings.Repeat("f",64)
 if _,e=federation.VerifyLinkedEvidence(changed,sourceHistory,destHistory,trust,sourceHistory.Head,destHistory.Head);e==nil{t.Fatal("altered delegation verified")}
 wrong:=trust;wrong.DestinationEvidence=spub
 if _,e=federation.VerifyLinkedEvidence(envelope,sourceHistory,destHistory,wrong,sourceHistory.Head,destHistory.Head);e==nil{t.Fatal("incorrect evidence identity verified")}
 if _,e=federation.VerifyLinkedEvidence(envelope,destHistory,sourceHistory,trust,destHistory.Head,sourceHistory.Head);e==nil{t.Fatal("swapped histories verified")}
 truncated,e:=signedevidence.InspectHistory(destHistory.Proofs[:len(destHistory.Proofs)-1]);if e!=nil{t.Fatal(e)}
 if _,e=federation.VerifyLinkedEvidence(envelope,sourceHistory,truncated,trust,sourceHistory.Head,destHistory.Head);e==nil{t.Fatal("truncated destination history verified against retained head")}
 if _,e=federation.VerifyLinkedEvidence(envelope,sourceHistory,signedevidence.History{},trust,sourceHistory.Head,destHistory.Head);e==nil{t.Fatal("missing destination evidence verified")}
 raw,_:=json.Marshal([]any{envelope,sourceHistory,destHistory})
 for _,v:=range []string{"fixture-destination-provider","fixture-app","fixture-operator","Checkout"}{if strings.Contains(string(raw),v){t.Fatal("raw input or credential in linked evidence")}}

}
