package server
import(
 "encoding/json"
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
  requestDigest:="sha256:"+strings.TrimPrefix(strings.TrimPrefix(rec.InputHash,"pul-request-v1:"),"sha256:")
  approval:="";if rec.ApprovalID!=""{approval=signedevidence.Digest([]byte("pul-approval-v1\x00"+rec.ApprovalID))}
  projected=append(projected,signedevidence.Receipt{ID:rec.ID,Principal:signedevidence.Digest([]byte("pul-principal-v1\x00"+rec.App)),Operation:rec.Operation,Mode:rec.Mode,Status:string(rec.ExecutionStatus),ProviderEffect:rec.ProviderEffect,RequestDigest:requestDigest,PolicyVersion:rec.PolicyVersion,ConnectorVersion:rec.ConnectorVersion,PolicyDecision:rec.PolicyDecision,ApprovalStatus:rec.ApprovalStatus,ApprovalDigest:approval,CreatedAt:rec.CreatedAt,UpdatedAt:rec.Timestamp})
 }
 bundle,err:=s.evidenceSigner.SignScoped(projected,scope,w.Header().Get("X-PUL-Truncated")=="true")
 if err!=nil{write(w,409,map[string]string{"error":"selected receipt lacks signable evidence"});return}
 raw,err:=json.Marshal(bundle);if err!=nil||len(raw)>signedevidence.MaxBundleBytes{write(w,413,map[string]string{"error":"signed evidence too large"});return}
 w.Header().Set("Content-Type","application/json");_,_=w.Write(raw)
}
