package server

import(
 "encoding/json"
 "net/http"
 "regexp"
 "strconv"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

var safeDigest=regexp.MustCompile("^(sha256:|pul-request-v1:)[0-9a-f]{64}$")
var safeConnection=regexp.MustCompile("^[a-z][a-z0-9_]*:[a-z][a-z0-9_-]{0,63}$")
func safePolicy(dec string)string{switch dec{case "allow":return "policy allowed";case "deny":return "policy denied";default:return "policy unavailable"}}
func errorCode(status model.ExecutionStatus,decision,message string)string{
 if message=="versioned named connection required for approval"{return "approval_connection_required"}
 if status==model.ExecUncertain{return "outcome_uncertain"}
 if message=="reauth_required"{return "reauth_required"}
 if message=="credential_missing"{return "credential_missing"}
 switch message{case "fixture_missing","fixture_invalid","fixture_disabled","fixture_timeout","fixture_rate_limited","fixture_provider_error","fixture_malformed_response":return message}
 if decision=="deny"{return "policy_denied"}
 switch status{case model.ExecRejected:return "approval_rejected";case model.ExecExpired:return "approval_expired";case model.ExecCancelled:return "approval_cancelled";default:return "execution_failed"}
}
func safeError(r model.Receipt)string{
 if r.ErrorCode=="approval_connection_required"{return "versioned named connection required for approval"}
 if r.Error==""&&r.ErrorCode==""{return ""}
 switch r.ErrorCode{case "fixture_missing","fixture_invalid","fixture_disabled","fixture_timeout","fixture_rate_limited","fixture_provider_error","fixture_malformed_response":return r.ErrorCode;case "outcome_uncertain":return "external outcome uncertain; reconcile before retrying";case "reauth_required":return "reauth_required";case "credential_missing":return "credential_missing";case "policy_denied":return "policy denied";case "approval_rejected":return "approval rejected";case "approval_expired":return "approval expired";case "approval_cancelled":return "approval cancelled";case "execution_failed":return "execution failed"}
 if r.ExecutionStatus==model.ExecUncertain{return "external outcome uncertain; reconcile before retrying"}
 return "execution failed"
}
// Reconstruct an allowlisted projection even for old receipts. Keep internal
// fingerprints/idempotency state intact; never export raw keys or payloads.
func(s *Server) safeReceipt(r model.Receipt)model.Receipt{
 out:=model.Receipt{SchemaVersion:1,ID:r.ID,Timestamp:r.Timestamp,CreatedAt:r.CreatedAt,App:r.App,Operation:"unknown",ApprovalID:r.ApprovalID,DurationMs:r.DurationMs}
 switch r.ExecutionStatus{case model.ExecCompleted,model.ExecFailed,model.ExecApprovalRequired,model.ExecRejected,model.ExecExpired,model.ExecCancelled,model.ExecInProgress,model.ExecUncertain,model.ExecSimulated:out.ExecutionStatus=r.ExecutionStatus}
 switch r.ProviderEffect{case "not_attempted","attempted_unknown","confirmed_success","confirmed_failure","none_simulated":out.ProviderEffect=r.ProviderEffect}
 if op,ok:=findOp(s.reg.Operations(),r.Operation);ok{out.Operation=op.Name;out.Risk=op.Risk}
 if safeConnection.MatchString(r.Connection){out.Connection=r.Connection}
 if safeDigest.MatchString(r.FederationDigest)&&strings.HasPrefix(r.FederationDigest,"sha256:"){out.FederationDigest=r.FederationDigest}
 if safeDigest.MatchString(r.InputHash){out.InputHash=r.InputHash}
 if safeDigest.MatchString(r.PolicyVersion){out.PolicyVersion=r.PolicyVersion}
 if safeDigest.MatchString(r.ConnectorVersion){out.ConnectorVersion=r.ConnectorVersion}
 switch r.PolicyDecision{case "allow","deny":out.PolicyDecision=r.PolicyDecision;out.PolicyReason=safePolicy(r.PolicyDecision)}
 switch r.ApprovalStatus{case "none","pending","approved","rejected","expired","cancelled":out.ApprovalStatus=r.ApprovalStatus}
 switch r.Mode{case "live","mock","replay","record":out.Mode=r.Mode;default:out.Mode="live"}
 if out.CreatedAt.IsZero(){out.CreatedAt=r.Timestamp}
 switch r.ExecutionStatus{case model.ExecCompleted:out.OutputSummary="provider response received";case model.ExecSimulated:out.OutputSummary="simulation"}
 if r.Error!=""||r.ErrorCode!=""{out.Error=safeError(r);out.ErrorCode=errorCode(r.ExecutionStatus,r.PolicyDecision,out.Error)}
 return out
}
func(s *Server) receiptScope(w http.ResponseWriter,r *http.Request)(string,bool){
 w.Header().Set("Cache-Control","no-store")
 app:=strings.TrimSpace(r.URL.Query().Get("app"))
 if header:=strings.TrimSpace(r.Header.Get("X-PUL-App"));header!=""{if app!=""&&header!=app{write(w,401,map[string]string{"error":"inconsistent app binding"});return "",false};app=header}
 if app==""{if ok,reason:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":reason});return "",false}}else if ok,reason:=s.authorizeExecution(r,app);!ok{write(w,401,map[string]string{"error":reason});return "",false}
 return app,true
}
func(s *Server) receiptPage(w http.ResponseWriter,r *http.Request,app string)([]model.Receipt,bool){
 limit:=100
 if raw:=r.URL.Query().Get("limit");raw!=""{v,err:=strconv.Atoi(raw);if err!=nil||v<1||v>1000{write(w,400,map[string]string{"error":"limit must be 1..1000"});return nil,false};limit=v}
 status:=r.URL.Query().Get("status")
 items:=make([]model.Receipt,0)
 // Legacy store interface returns all projections; bounded response, not
 // database streaming. Admission quota bounds new retained receipt count.
 for _,rec:=range s.st.ListReceipts(){
  if app!=""&&rec.App!=app||status!=""&&string(rec.ExecutionStatus)!=status{continue}
  if len(items)==limit{w.Header().Set("X-PUL-Truncated","true");break}
  items=append(items,s.safeReceipt(rec))
 }
 return items,true
}
type exportReceipt struct{
 SchemaVersion int `json:"schemaVersion"`
 ReceiptID string `json:"receiptId"`
 ExecutionID string `json:"executionId"`
 PrincipalID string `json:"principalId"`
 Operation string `json:"operation"`
 ConnectionID string `json:"connectionId"`
 ConnectorVersion string `json:"connectorVersion"`
 Mode string `json:"mode"`
 Status string `json:"status"`
 ProviderEffect string `json:"providerEffect"`
 RequestDigest string `json:"requestDigest"`
 PolicyVersion string `json:"policyVersion"`
 ApprovalID string `json:"approvalId,omitempty"`
 CreatedAt time.Time `json:"createdAt"`
 UpdatedAt time.Time `json:"updatedAt"`
 ErrorCode string `json:"errorCode,omitempty"`
}
func(s *Server) exportReceipts(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 items,ok:=s.receiptPage(w,r,app);if !ok{return}
 // Historical records may lack version/digest/time fields. Do not invent
 // evidence to make them conform: reject export and preserve legacy list.
 for _,rec:=range items{if rec.InputHash==""||rec.PolicyVersion==""||rec.ConnectorVersion==""||rec.Timestamp.IsZero()||rec.ExecutionStatus==""||rec.ProviderEffect==""{write(w,409,map[string]string{"error":"selected legacy receipt lacks versioned evidence; use legacy list"});return}}
 w.Header().Set("Content-Type","application/x-ndjson")
 enc:=json.NewEncoder(w)
 for _,rec:=range items{
  conn:=rec.Connection;if conn==""{conn="none"}
  digest:="sha256:"+strings.TrimPrefix(strings.TrimPrefix(rec.InputHash,"pul-request-v1:"),"sha256:")
  status:=string(rec.ExecutionStatus);if rec.PolicyDecision=="deny"&&rec.ProviderEffect=="not_attempted"{status="denied"}
  if err:=enc.Encode(exportReceipt{1,rec.ID,rec.ID,rec.App,rec.Operation,conn,rec.ConnectorVersion,rec.Mode,status,rec.ProviderEffect,digest,rec.PolicyVersion,rec.ApprovalID,rec.CreatedAt,rec.Timestamp,rec.ErrorCode});err!=nil{return}
 }
}
func(s *Server) pruneReceipts(w http.ResponseWriter,r *http.Request){
 if ok,reason:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":reason});return}
 var in struct{Before time.Time `json:"before"`;Confirm bool `json:"confirm"`}
 if !decodeRequest(w,r,&in){return}
 if !in.Confirm||in.Before.IsZero()||in.Before.After(time.Now().Add(-24*time.Hour)){write(w,400,map[string]string{"error":"confirm and cutoff at least 24 hours in past required"});return}
 n,err:=s.st.PruneReceipts(in.Before);if err!=nil{write(w,500,map[string]string{"error":"retention operation failed"});return}
 write(w,200,map[string]int{"removed":n})
}
func(s *Server) diagnostics(w http.ResponseWriter,r *http.Request){
 if ok,reason:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":reason});return}
 w.Header().Set("Cache-Control","no-store")
 recs:=s.st.ListReceipts();counts:=map[string]int{}
 for _,rec:=range recs{switch rec.ExecutionStatus{case model.ExecCompleted,model.ExecFailed,model.ExecApprovalRequired,model.ExecRejected,model.ExecExpired,model.ExecCancelled,model.ExecInProgress,model.ExecUncertain,model.ExecSimulated:counts[string(rec.ExecutionStatus)]++;default:counts["unknown"]++}}
 limit:=model.EvidenceLimit()
 write(w,200,map[string]any{"receiptCount":len(recs),"receiptLimit":limit,"admissionAvailable":limit>len(recs),"statusCounts":counts,"remoteTelemetry":false})
}
