package server

import (
 "context"
 "errors"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/policy"
 "net/http"
 "os"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/recording"
)

func uncertain(id,mode string)model.ExecutionResult{
 return model.ExecutionResult{Status:model.ExecUncertain,ReceiptID:id,ExecutionID:id,Mode:mode,ProviderEffect:"attempted_unknown",Error:"external outcome uncertain; reconcile before retrying"}
}

// finish never reports completed unless the terminal projection/event was persisted.
func(s *Server) finish(req model.ExecutionRequest,op model.Operation,dec model.PolicyDecision,id string,status model.ExecutionStatus,effect,summary,message string,out map[string]any,started time.Time,approval string,code int)(model.ExecutionResult,int){
 rec:=s.buildReceipt(id,req,op,dec,status,summary,message,started,approval)
 rec.ProviderEffect=effect
 if prior,ok:=s.st.GetReceipt(id);ok{rec.ApprovalID=prior.ApprovalID;if prior.PolicyVersion!=""{rec.PolicyVersion=prior.PolicyVersion};if prior.ConnectorVersion!=""{rec.ConnectorVersion=prior.ConnectorVersion}}
 if rec.Mode==""{rec.Mode="live"}
 if status==model.ExecSimulated{rec.OutputSummary="simulation";rec.Mode="mock";if out["mode"]=="replay"{rec.Mode="replay"}}
 s.attestReceipt(&rec)
 if err:=s.st.SaveReceipt(rec);err!=nil{
  if effect!="not_attempted"&&effect!="none_simulated"{return uncertain(id,req.Mode),http.StatusServiceUnavailable}
  if errors.Is(err,model.ErrEvidenceQuota){return model.ExecutionResult{Status:model.ExecFailed,ProviderEffect:"not_attempted",Error:"execution evidence quota reached"},507}
 return model.ExecutionResult{Status:model.ExecFailed,ReceiptID:id,ExecutionID:id,ProviderEffect:"not_attempted",Error:"execution evidence persistence failed"},500
 }
 return model.ExecutionResult{Status:status,ReceiptID:id,ExecutionID:id,ProviderEffect:effect,Mode:rec.Mode,Error:message,ErrorCode:rec.ErrorCode,Output:out},code
}

// dispatch is shared by REST, legacy MCP and approved execution. Every connector
// invocation (including requests without an idempotency key) has durable intent.
func(s *Server) dispatch(ctx context.Context,req model.ExecutionRequest,op model.Operation,dec model.PolicyDecision,id string,started time.Time,approval string)(model.ExecutionResult,int){
 s.appMutation.Lock()
 app,ok:=s.st.GetApp(req.Caller.App)
 if !ok{s.appMutation.Unlock();return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","application unavailable",nil,started,approval,403)}
 dec=s.executionPolicy(app,op,req)
 if dec.Decision!="allow"||dec.ApprovalRequired{s.appMutation.Unlock();return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","policy changed; resubmit request",nil,started,approval,403)}
 c,binding,err:=s.resolveConnector(ctx,req,op,app)
 if err!=nil{s.appMutation.Unlock();if errors.Is(err,connections.ErrReauth){return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","reauth_required",nil,started,approval,409)};return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","connection unavailable or not authorized",nil,started,approval,403)}
 if len(req.FederationProof)>0&&!s.validFederationRequest(req,true){s.appMutation.Unlock();return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","federation admission changed",nil,started,approval,403)}
 rec:=s.buildReceipt(id,req,op,dec,model.ExecInProgress,"","",started,approval)
 rec.PolicyVersion=policy.Version(app);rec.ProviderEffect="attempted_unknown"
 s.attestReceipt(&rec)
 err=s.st.SaveReceipt(rec)
 s.appMutation.Unlock()
 if err!=nil{if errors.Is(err,model.ErrEvidenceQuota){return model.ExecutionResult{Status:model.ExecFailed,ProviderEffect:"not_attempted",Error:"execution evidence quota reached"},507};return model.ExecutionResult{Status:model.ExecFailed,ReceiptID:id,ExecutionID:id,ProviderEffect:"not_attempted",Error:"dispatch intent persistence failed"},500}
 return s.invokeConnector(ctx,c,req,op,dec,id,started,approval,binding)
}
func(s *Server) invokeConnector(ctx context.Context,c connector.Connector,req model.ExecutionRequest,op model.Operation,dec model.PolicyDecision,id string,started time.Time,approval,binding string)(model.ExecutionResult,int){
 if routed,ok:=c.(*federationOutbound);ok{return s.invokeFederated(ctx,routed,req,op,dec,id,started,approval,binding)}
 connectorStarted:=time.Now()
 out,err:=c.Execute(ctx,req)
 outcome:="completed";if err!=nil{outcome="uncertain"}
 if out["mode"]=="dry_run"||out["mode"]=="catalog_only"||out["mode"]=="synthetic_sandbox"||out["mode"]=="mock"||out["mode"]=="replay"{outcome="simulated"}
 s.telemetry.RecordContext(ctx,req.Caller.App,id,"connector",outcome,connectorStarted,time.Now())
 if err!=nil {
  if errors.Is(err,connector.ErrCredentialsMissing){return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","credential_missing",nil,started,approval,424)}
  // The generic connector contract cannot prove whether the provider acted.
  result,code:=s.finish(req,op,dec,id,model.ExecUncertain,"attempted_unknown","","external outcome uncertain; reconcile before retrying",nil,started,approval,503)
  // Persist only the typed error observation, never assert the provider effect.
  if kind:=recording.ClassifyFailure(err);kind!=""&&result.Status==model.ExecUncertain{
   if persisted,ok:=s.st.GetReceipt(id);ok&&persisted.ExecutionStatus==model.ExecUncertain{s.captureObservation(req,op,id,binding,kind,nil)}
  }
  return result,code
 }
 simulated:=out["mode"]=="dry_run"||out["mode"]=="catalog_only"||out["mode"]=="synthetic_sandbox"||out["mode"]=="mock"||out["mode"]=="replay"
 if simulated{
  if req.Mode=="live"||os.Getenv("PUL_REQUIRE_LIVE")=="true"{return s.finish(req,op,dec,id,model.ExecFailed,"none_simulated","","provider execution is not live",nil,started,approval,503)}
  return s.finish(req,op,dec,id,model.ExecSimulated,"none_simulated","simulation", "",out,started,approval,200)
 }
 result,code:=s.finish(req,op,dec,id,model.ExecCompleted,"confirmed_success",summary(out),"",out,started,approval,200)
 if result.Status==model.ExecCompleted{s.captureObservation(req,op,id,binding,"success",out)}
 return result,code
}
func(s *Server) captureObservation(req model.ExecutionRequest,op model.Operation,id,binding,kind string,out map[string]any){
 if s.recordings==nil||len(req.FederationProof)!=0{return}
 s.appMutation.Lock();defer s.appMutation.Unlock()
 app,ok:=s.st.GetApp(req.Caller.App)
 if !ok||!s.recordings.Allows(app,op,req){return}
 dec:=policy.EvaluateRequest(app,op,req,s.reg.Operations());if dec.Decision!="allow"||dec.ApprovalRequired{return}
 if s.connections==nil{return};current,err:=s.connections.RecordingBinding(req.Connection,app,op);if err!=nil||current!=binding{return}
 if kind=="success"{_ = s.recordings.Capture(app,op,req,id,binding,out)}else{_ = s.recordings.CaptureFailure(app,op,req,id,binding,kind)}
}
