package server
import(
 "crypto/ed25519"
 "crypto/rand"
 "encoding/json"
 "testing"
 "github.com/vaibhav/pul/internal/signedevidence"
)
func TestF19ScopedSignedExport(t *testing.T){
 h:=f07Setup(t,"sqlite")
 pub,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 signer,err:=signedevidence.NewSigner(priv);if err!=nil{t.Fatal(err)}
 h.s.EnableEvidenceSigner(signer)
 h.handler=h.s.Handler()
 r:=h.run(t,"read","fixture-idempotency-secret",200)
 path:="/v1/evidence/signed"
 w:=h.call("GET",path,"","a");if w.Code!=200{t.Fatal("signed export failed",w.Code)}
 noFixtureLeak(t,w.Body.String())
 trust:=map[string]ed25519.PublicKey{signedevidence.KeyID(pub):pub}
 if err=signedevidence.Verify(w.Body.Bytes(),trust);err!=nil{t.Fatal("signed export invalid",err)}
 var b signedevidence.Bundle;if json.Unmarshal(w.Body.Bytes(),&b)!=nil||len(b.Receipts)!=1||b.Receipts[0].Receipt.ID!=r.ReceiptID{t.Fatal("wrong receipt")}
 if w=h.call("GET",path+"?app=a","","b");w.Code!=401{t.Fatal("scope forgery accepted")}
 if w=h.call("GET",path,"","b");w.Code!=200||json.Unmarshal(w.Body.Bytes(),&b)!=nil||len(b.Receipts)!=0{t.Fatal("foreign receipt disclosed")}
 if w=h.call("GET",path,"","");w.Code!=401{t.Fatal("anonymous signed export")}
 if h.c.calls.Load()!=1{t.Fatal("export dispatched provider")}
}

func TestF19PersistedExecutionAttestation(t *testing.T){
 for _,mode:=range []string{"sqlite","file"}{t.Run(mode,func(t *testing.T){
  h:=f07Setup(t,mode);pub,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
  signer,err:=signedevidence.NewSigner(priv);if err!=nil{t.Fatal(err)}
  h.s.EnableEvidenceSigner(signer);h.handler=h.s.Handler()
  r:=h.run(t,"read","attested",200)
  path:="/v1/evidence/attestation/"+r.ReceiptID
  w:=h.call("GET",path,"","a");if w.Code!=200{t.Fatal("execution attestation absent",w.Code)}
  trust:=map[string]ed25519.PublicKey{signedevidence.KeyID(pub):pub}
  if err=signedevidence.Verify(w.Body.Bytes(),trust);err!=nil{t.Fatal("attestation invalid",err)}
  var b signedevidence.Bundle;if json.Unmarshal(w.Body.Bytes(),&b)!=nil||b.Manifest.Purpose!=signedevidence.ExecutionPurpose||len(b.Receipts)!=1{t.Fatal("not execution-time attestation")}
  noFixtureLeak(t,w.Body.String())
  if w=h.call("GET",path,"","b");w.Code!=404{t.Fatal("foreign attestation disclosed")}
  _,newPriv,_:=ed25519.GenerateKey(rand.Reader);rotated,_:=signedevidence.NewSigner(newPriv);h.s.EnableEvidenceSigner(rotated)
  if w=h.call("GET",path,"","a");w.Code!=200||signedevidence.Verify(w.Body.Bytes(),trust)!=nil{t.Fatal("rotation changed historical proof")}
  rec,ok:=h.st.GetReceipt(r.ReceiptID);if !ok{t.Fatal("receipt missing")}
  originalProof:=append([]byte(nil),rec.ExecutionAttestation...)
  var injected map[string]any;if json.Unmarshal(originalProof,&injected)!=nil{t.Fatal("proof missing")};injected["extra"]="fixture-provider-secret";rec.ExecutionAttestation,_=json.Marshal(injected)
  if err=h.st.SaveReceipt(rec);err!=nil{t.Fatal(err)};if w=h.call("GET",path,"","a");w.Code!=409{t.Fatal("untrusted extra attestation field accepted")};noFixtureLeak(t,w.Body.String())
  rec.ExecutionAttestation=originalProof
  rec.ProviderEffect="attempted_unknown";if err=h.st.SaveReceipt(rec);err!=nil{t.Fatal(err)}
  if w=h.call("GET",path,"","a");w.Code!=409{t.Fatal("tampered state returned as matching attestation")}
  pending:=h.run(t,"write","approval-attested",202)
  if w=h.call("GET","/v1/evidence/attestation/"+pending.ReceiptID,"","a");w.Code!=200{t.Fatal("pending attestation absent")}
  if w=h.call("POST","/v1/approvals/"+pending.ApprovalID+"/approve","{}","admin");w.Code!=200{t.Fatal("approval failed",w.Code)}
  if w=h.call("GET","/v1/evidence/attestation/"+pending.ReceiptID,"","a");w.Code!=200{t.Fatal("approved terminal attestation absent")}
  newPub:=newPriv.Public().(ed25519.PublicKey);trust[signedevidence.KeyID(newPub)]=newPub
  if err=signedevidence.Verify(w.Body.Bytes(),trust);err!=nil{t.Fatal("terminal proof invalid",err)}
  if json.Unmarshal(w.Body.Bytes(),&b)!=nil||b.Receipts[0].Receipt.Status!="completed"||b.Receipts[0].Receipt.ApprovalStatus!="approved"{t.Fatal("terminal proof not bound")}
 })}
}

func TestF19HistoricalProofChain(t *testing.T){
 h:=f07Setup(t,"sqlite")
 pub,key,_:=ed25519.GenerateKey(rand.Reader);signer,_:=signedevidence.NewSigner(key);h.s.EnableEvidenceSigner(signer);h.handler=h.s.Handler()
 pending:=h.run(t,"write","fixture-chain",202)
 path:="/v1/evidence/history/"+pending.ReceiptID
 w:=h.call("GET",path,"","a");if w.Code!=200{t.Fatal("pending history unavailable",w.Code)}
 var old signedevidence.History;if json.Unmarshal(w.Body.Bytes(),&old)!=nil||len(old.Proofs)!=1{t.Fatal("missing genesis")}
 newPub,newKey,_:=ed25519.GenerateKey(rand.Reader);next,_:=signedevidence.NewSigner(newKey);h.s.EnableEvidenceSigner(next)
 if w=h.call("POST","/v1/approvals/"+pending.ApprovalID+"/approve","{}","admin");w.Code!=200{t.Fatal("approval failed")}
 w=h.call("GET",path,"","a");if w.Code!=200{t.Fatal("history unavailable",w.Code)}
 var chain signedevidence.History;if json.Unmarshal(w.Body.Bytes(),&chain)!=nil||len(chain.Proofs)!=3{t.Fatal("missing transitions")}
 trust:=map[string]ed25519.PublicKey{signedevidence.KeyID(pub):pub,signedevidence.KeyID(newPub):newPub}
 if err:=signedevidence.VerifyHistory(chain,trust,chain.Head);err!=nil{t.Fatal("history invalid",err)}
 if err:=signedevidence.VerifyHistory(old,trust,chain.Head);err==nil{t.Fatal("rollback accepted against pinned head")}
 if err:=signedevidence.VerifyHistory(chain,trust,"");err==nil{t.Fatal("missing external head accepted")}
 for _,proofs:=range [][]json.RawMessage{{chain.Proofs[1],chain.Proofs[2]},{chain.Proofs[0],chain.Proofs[2]},{chain.Proofs[0],chain.Proofs[0],chain.Proofs[2]}}{
  altered:=chain;altered.Proofs=proofs;if signedevidence.VerifyHistory(altered,trust,chain.Head)==nil{t.Fatal("deletion or replay accepted")}
 }
 delete(trust,signedevidence.KeyID(pub));if signedevidence.VerifyHistory(chain,trust,chain.Head)==nil{t.Fatal("revoked key accepted")}
 if w=h.call("GET",path,"","b");w.Code!=404{t.Fatal("foreign history disclosed")}
 noFixtureLeak(t,w.Body.String())
}
