package server
import("net/http";"regexp";"strings";"github.com/vaibhav/pul/internal/model")
var executionID=regexp.MustCompile("^rec_[0-9]{1,20}$")
func(s *Server) executionStatus(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 id:=strings.TrimPrefix(r.URL.Path,"/v1/executions/")
 if !executionID.MatchString(id){write(w,404,map[string]string{"error":"execution not found"});return}
 rec,ok:=s.st.GetReceipt(id);if !ok||app!=""&&rec.App!=app{write(w,404,map[string]string{"error":"execution not found"});return}
 safe:=s.safeReceipt(rec)
 write(w,200,model.ExecutionResult{Status:safe.ExecutionStatus,ExecutionID:safe.ID,ReceiptID:safe.ID,ApprovalID:safe.ApprovalID,Mode:safe.Mode,ProviderEffect:safe.ProviderEffect,Error:safeError(safe)})
}
