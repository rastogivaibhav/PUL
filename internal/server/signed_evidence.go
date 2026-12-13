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
 return signedevidence.Receipt{ID:rec.ID,Principal:signedevidence.Digest([]byte("pul-principal-v1\x00"+rec.App)),Operation:rec.Operation,Mode:rec.Mode,Status:string(rec.ExecutionStatus),ProviderEffect:rec.ProviderEffect,RequestDigest:requestDigest,PolicyVersion:rec.PolicyVersion,ConnectorVersion:rec.ConnectorVersion,PolicyDecision:rec.PolicyDecision,ApprovalStatus:rec.ApprovalStatus,ApprovalDigest:approval,CreatedAt:rec.CreatedAt.UTC(),UpdatedAt:rec.Timestamp.UTC()}
}
// Attach to the same receipt JSON written by the existing atomic persistence
// path. No separate best-effort append, and no changes to execution outcome.
// Invalid or legacy projections remain explicitly unsigned.
func(s *Server) attestReceipt(rec *model.Receipt){
 if s.evidenceSigner==nil{return}
 rec.ExecutionAttestation=nil
 bundle,err:=s.evidenceSigner.Attest(evidenceProjection(s.safeReceipt(*rec)));if err!=nil{return}
 raw,err:=json.Marshal(bundle);if err==nil&&len(raw)<=signedevidence.MaxBundleBytes{rec.ExecutionAttestation=raw}
}
func(s *Server) executionAttestation(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 rec,exists:=s.st.GetReceipt(r.PathValue("id"))
 if !exists||app!=""&&app!=rec.App{write(w,404,map[string]string{"error":"receipt unavailable"});return}
 // Never regenerate a transition attestation at export. Refuse mismatched
 // state and leave independent cryptographic trust validation to verifier.
 var b signedevidence.Bundle
 if len(rec.ExecutionAttestation)==0||len(rec.ExecutionAttestation)>signedevidence.MaxBundleBytes||json.Unmarshal(rec.ExecutionAttestation,&b)!=nil||b.Manifest.Purpose!=signedevidence.ExecutionPurpose||len(b.Receipts)!=1{
  write(w,409,map[string]string{"error":"execution attestation unavailable"});return
 }
 expected,_:=json.Marshal(evidenceProjection(s.safeReceipt(rec)));actual,_:=json.Marshal(b.Receipts[0].Receipt)
 if !bytes.Equal(expected,actual){write(w,409,map[string]string{"error":"receipt does not match execution attestation"});return}
 var compact bytes.Buffer
 if json.Compact(&compact,rec.ExecutionAttestation)!=nil{write(w,409,map[string]string{"error":"invalid attestation"});return}
 w.Header().Set("Content-Type","application/json");_,_=w.Write(compact.Bytes())
}
