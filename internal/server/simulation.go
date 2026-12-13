package server
import(
 "os"
 "time"
 "github.com/vaibhav/pul/internal/fixtures"
 "github.com/vaibhav/pul/internal/recording"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/policy"
)
// EnableFixtures is startup-only; catalogue is immutable and scoped by app.
func(s *Server) EnableFixtures(c *fixtures.Catalog){s.fixtures=c}
// EnableRecordings is startup-only and operator-scoped.
func(s *Server) EnableRecordings(r *recording.Store){s.recordings=r}
func(s *Server) simulate(req model.ExecutionRequest,op model.Operation,id string,started time.Time)(model.ExecutionResult,int){
 s.appMutation.Lock();defer s.appMutation.Unlock()
 app,ok:=s.st.GetApp(req.Caller.App)
 dec:=policy.EvaluateRequest(app,op,req,s.reg.Operations())
 if !ok||dec.Decision!="allow"{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","policy denied",nil,started,"none",403)}
 // No approval or credential resolution is performed. A simulated write
 // cannot create or consume a real approval. Production profiles fail closed.
 if app.Environment!="local"||os.Getenv("PUL_REQUIRE_LIVE")=="true"{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","fixture_disabled",nil,started,"none",400)}
 if req.FixtureNamespace==recording.Namespace{
  if dec.ApprovalRequired{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","recorded replay requires an approval-free read grant",nil,started,"none",403)}
  if s.recordings==nil||!s.recordings.Allows(app,op,req)||req.Mode!="replay"{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","fixture_disabled",nil,started,"none",400)}
  if s.connections==nil{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","fixture_disabled",nil,started,"none",400)}
  binding,err:=s.connections.RecordingBinding(req.Connection,app,op);if err!=nil{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","fixture_disabled",nil,started,"none",400)}
  r,err:=s.recordings.Replay(app,op,req,binding);if err!=nil{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","fixture_missing",nil,started,"none",404)}
  code:=200;if r.ErrorCode()!=""{code=422}
  return s.finish(req,op,dec,id,model.ExecSimulated,"none_simulated","simulation",r.ErrorCode(),r.Output(),started,"none",code)
 }
 if s.fixtures==nil{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","fixture_disabled",nil,started,"none",400)}
 f,err:=s.fixtures.Lookup(req,op);if err!=nil{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","",err.Error(),nil,started,"none",404)}
 code:=200;if f.Status=="failure"{code=422}
 return s.finish(req,op,dec,id,model.ExecSimulated,"none_simulated","simulation",f.ErrorCode,f.Output(req.Mode),started,"none",code)
}

// Idempotent responses must not bypass current recording authorization or expiry.
func(s *Server) recordedReplayStillAuthorized(req model.ExecutionRequest,receipt model.Receipt)bool{
 s.appMutation.Lock();defer s.appMutation.Unlock()
 app,ok:=s.st.GetApp(req.Caller.App);if !ok||app.Environment!="local"||os.Getenv("PUL_REQUIRE_LIVE")=="true"||s.connections==nil||s.recordings==nil{return false}
 op,ok:=findOp(s.reg.Operations(),req.Operation);if !ok||!s.recordings.Allows(app,op,req){return false}
 dec:=policy.EvaluateRequest(app,op,req,s.reg.Operations());if dec.Decision!="allow"||dec.ApprovalRequired{return false}
 binding,err:=s.connections.RecordingBinding(req.Connection,app,op);if err!=nil{return false}
 r,err:=s.recordings.Replay(app,op,req,binding);return err==nil&&r.ErrorCode()==receipt.ErrorCode&&!receipt.Timestamp.IsZero()&&!r.CreatedAt.After(receipt.Timestamp)
}
