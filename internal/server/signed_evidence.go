package server
import(
 "encoding/json"
 "bytes"
 "github.com/vaibhav/pul/internal/model"
 "net/http"
 "strings"
 "github.com/vaibhav/pul/internal/signedevidence"
)
// EnableEvidenceSigner is startup-only configuration, never agent-controlled.
func(s *Server) EnableEvidenceSigner(signer *signedevidence.Signer){s.evidenceSigner=signer}
func(s *Server) signedEvidence(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 if s.evidenceSigner==nil{write(w,503,map[string]string{"error":"signed evidence unavailable"});return}
 rows,ok:=s.receiptPage(w,r,app);if !ok{return}
 scope:="operator";if app!=""{scope=signedevidence.Digest([]byte("pul-principal-v1\x00"+app))}
 projected:=make([]signedevidence.Receipt,0,len(rows))
 for _,rec:=range rows{
  projected=append(projected,evidenceProjection(rec))
 }
 bundle,err:=s.evidenceSigner.SignScoped(projected,scope,w.Header().Get("X-PUL-Truncated")=="true")
 if err!=nil{write(w,409,map[string]string{"error":"selected receipt lacks signable evidence"});return}
 raw,err:=json.Marshal(bundle);if err!=nil||len(raw)>signedevidence.MaxBundleBytes{write(w,413,map[string]string{"error":"signed evidence too large"});return}
 w.Header().Set("Content-Type","application/json");_,_=w.Write(raw)
}

func evidenceProjection(rec model.Receipt)signedevidence.Receipt{
 requestDigest:="sha256:"+strings.TrimPrefix(strings.TrimPrefix(rec.InputHash,"pul-request-v1:"),"sha256:")
 approval:="";if rec.ApprovalID!=""{approval=signedevidence.Digest([]byte("pul-approval-v1\x00"+rec.ApprovalID))}
 return signedevidence.Receipt{FederationDigest:rec.FederationDigest,ID:rec.ID,Principal:signedevidence.Digest([]byte("pul-principal-v1\x00"+rec.App)),Operation:rec.Operation,Mode:rec.Mode,Status:string(rec.ExecutionStatus),ProviderEffect:rec.ProviderEffect,RequestDigest:requestDigest,PolicyVersion:rec.PolicyVersion,ConnectorVersion:rec.ConnectorVersion,PolicyDecision:rec.PolicyDecision,ApprovalStatus:rec.ApprovalStatus,ApprovalDigest:approval,CreatedAt:rec.CreatedAt.UTC(),UpdatedAt:rec.Timestamp.UTC()}
}
// Attach to the same receipt JSON written by the existing atomic persistence
// path. No separate best-effort append, and no changes to execution outcome.
// Invalid or legacy projections remain explicitly unsigned.
func(s *Server) attestReceipt(rec *model.Receipt){
 rec.ExecutionAttestation=nil;rec.ExecutionHistory=nil
 var proofs []json.RawMessage
 if prior,ok:=s.st.GetReceipt(rec.ID);ok{
  proofs=prior.ExecutionHistory
  if len(proofs)==0&&len(prior.ExecutionAttestation)>0{proofs=[]json.RawMessage{prior.ExecutionAttestation}}
  if len(proofs)>0{
   checked,err:=signedevidence.InspectHistory(proofs);if err!=nil{return}
   rec.ExecutionHistory=checked.Proofs
   last,err:=signedevidence.Parse(checked.Proofs[len(checked.Proofs)-1]);if err!=nil{return}
   expected,_:=json.Marshal(evidenceProjection(s.safeReceipt(prior)));actual,_:=json.Marshal(last.Receipts[0].Receipt)
   if !bytes.Equal(expected,actual){return}
  }
 }
 if s.evidenceSigner==nil||len(rec.ExecutionHistory)>=signedevidence.MaxHistory{return}
 previous:="";if len(rec.ExecutionHistory)>0{previous=signedevidence.Digest(rec.ExecutionHistory[len(rec.ExecutionHistory)-1])}
 bundle,err:=s.evidenceSigner.AttestNext(evidenceProjection(s.safeReceipt(*rec)),len(rec.ExecutionHistory)+1,previous);if err!=nil{return}
 raw,err:=json.Marshal(bundle);if err==nil&&len(raw)<=signedevidence.MaxProofBytes{rec.ExecutionAttestation=raw;rec.ExecutionHistory=append(rec.ExecutionHistory,raw)}
}
func(s *Server) executionAttestation(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 rec,exists:=s.st.GetReceipt(r.PathValue("id"))
 if !exists||app!=""&&app!=rec.App{write(w,404,map[string]string{"error":"receipt unavailable"});return}
 // Never regenerate a transition attestation at export. Refuse mismatched
 // state and leave independent cryptographic trust validation to verifier.
 b,err:=signedevidence.Parse(rec.ExecutionAttestation)
 if err!=nil||b.Manifest.Purpose!=signedevidence.ExecutionPurpose||len(b.Receipts)!=1{
  write(w,409,map[string]string{"error":"execution attestation unavailable"});return
 }
 expected,_:=json.Marshal(evidenceProjection(s.safeReceipt(rec)));actual,_:=json.Marshal(b.Receipts[0].Receipt)
 if !bytes.Equal(expected,actual){write(w,409,map[string]string{"error":"receipt does not match execution attestation"});return}
 raw,err:=json.Marshal(b);if err!=nil{write(w,409,map[string]string{"error":"invalid attestation"});return}
 w.Header().Set("Content-Type","application/json");_,_=w.Write(raw)
}

func(s *Server) executionHistory(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 rec,exists:=s.st.GetReceipt(r.PathValue("id"));if !exists||app!=""&&app!=rec.App{write(w,404,map[string]string{"error":"receipt unavailable"});return}
 proofs:=rec.ExecutionHistory;if len(proofs)==0&&len(rec.ExecutionAttestation)>0{proofs=[]json.RawMessage{rec.ExecutionAttestation}}
 checked,err:=signedevidence.InspectHistory(proofs)
 if err!=nil{write(w,409,map[string]string{"error":"execution history unavailable"});return}
 last,err:=signedevidence.Parse(checked.Proofs[len(checked.Proofs)-1]);if err!=nil{write(w,409,map[string]string{"error":"execution history unavailable"});return}
 expected,_:=json.Marshal(evidenceProjection(s.safeReceipt(rec)));actual,_:=json.Marshal(last.Receipts[0].Receipt)
 if !bytes.Equal(expected,actual){write(w,409,map[string]string{"error":"history does not match current receipt"});return}
 write(w,200,checked)
}
