package server
import("net/http";"regexp";"strings";"time";"encoding/json";"github.com/vaibhav/pul/internal/model")
var executionID=regexp.MustCompile("^rec_[0-9]{1,20}$")
func(s *Server) executionStatus(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 id:=strings.TrimPrefix(r.URL.Path,"/v1/executions/")
 if !executionID.MatchString(id){write(w,404,map[string]string{"error":"execution not found"});return}
 rec,ok:=s.st.GetReceipt(id);if !ok||app!=""&&rec.App!=app{write(w,404,map[string]string{"error":"execution not found"});return}
 safe:=s.safeReceipt(rec)
 write(w,200,model.ExecutionResult{Status:safe.ExecutionStatus,ExecutionID:safe.ID,ReceiptID:safe.ID,ApprovalID:safe.ApprovalID,Mode:safe.Mode,ProviderEffect:safe.ProviderEffect,Error:safeError(safe)})
}

 // Cancellation consumes only a still-pending owned approval, atomically.
 // It never approves, dispatches, or claims rollback of an admitted effect.
func(s *Server) cancelExecution(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 if app==""{write(w,401,map[string]string{"error":"application scope required"});return}
 id:=r.PathValue("id");if !executionID.MatchString(id){write(w,404,map[string]string{"error":"execution not found"});return}
 if r.ContentLength!=0{var body map[string]json.RawMessage;if !decodeRequest(w,r,&body){return};if len(body)!=0{write(w,400,map[string]string{"error":"cancel accepts no replacement input"});return}}
 s.appMutation.Lock();defer s.appMutation.Unlock()
 if ok,_:=s.authorizeExecution(r,app);!ok{write(w,401,map[string]string{"error":"application authorization required"});return}
 rec,ok:=s.st.GetReceipt(id);if !ok||rec.App!=app{write(w,404,map[string]string{"error":"execution not found"});return}
 if rec.ExecutionStatus!=model.ExecApprovalRequired||rec.ProviderEffect!="not_attempted"||rec.ApprovalID==""{write(w,409,map[string]string{"error":"only pending approvals can be cancelled; reconcile admitted effects"});return}
 approval,ok:=s.st.GetApproval(rec.ApprovalID);if !ok||approval.App!=app||approval.ReceiptID!=id||approval.Status!="pending"{write(w,409,map[string]string{"error":"approval no longer pending"});return}
 next:=approval;now:=time.Now().UTC();next.Status="cancelled";next.DecidedAt=&now;next.DecisionBy="application:"+app
 rec.Timestamp=now;rec.ExecutionStatus=model.ExecCancelled;rec.ApprovalStatus="cancelled";rec.ErrorCode="approval_cancelled";rec.Error="approval cancelled"
 if err:=s.st.ClaimApproval(approval,next,rec);err!=nil{write(w,409,map[string]string{"error":"approval claim failed; reconcile"});return}
 write(w,200,model.ExecutionResult{Status:model.ExecCancelled,ExecutionID:id,ReceiptID:id,ApprovalID:approval.ID,Mode:rec.Mode,ProviderEffect:"not_attempted",Error:"approval cancelled"})
}
