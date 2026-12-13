package server

import (
 "context"
 "encoding/json"
 "errors"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/federation"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/policy"
 "github.com/vaibhav/pul/internal/telemetry"
)

// The source uses the ordinary local operation contract and policy engine,
// plus an independent approval for the data transfer even for read operations.
func(s *Server)executionPolicy(app model.App,op model.Operation,req model.ExecutionRequest)model.PolicyDecision{
 dec:=policy.EvaluateRequest(app,op,req,s.reg.Operations())
 if dec.Decision=="allow"&&federation.IsOutboundConnection(req.Connection){
  dec.ApprovalRequired=true;dec.Reason="federated transmission requires local approval"
 }
 return dec
}

type federationOutbound struct{route federation.OutboundRoute;op model.Operation}
func(c *federationOutbound)Provider()string{return c.op.Provider}
func(c *federationOutbound)Operations()[]model.Operation{return []model.Operation{c.op}}
func(c *federationOutbound)Health(context.Context)error{return errors.New("federated execution is not enabled")}
func(c *federationOutbound)Execute(context.Context,model.ExecutionRequest)(map[string]any,error){return nil,errors.New("federated execution requires durable runtime admission")}

func(s *Server)resolveFederationOutbound(req model.ExecutionRequest,op model.Operation,app model.App)(connector.Connector,string,error){
 if s.federation==nil||s.federationDeliver==nil||s.evidenceSigner==nil||app.TokenHash==""||federationApp(app.ID)||len(req.FederationProof)!=0||req.Mode!="live"||req.Environment!=app.Environment||req.IdempotencyKey==""{return nil,"",errors.New("federated execution unavailable")}
 route,binding,e:=s.federation.OutboundRoute(app.ID,req.Connection,app.Environment,op,time.Now())
 if e!=nil{return nil,"",e}
 return &federationOutbound{route,op},binding,nil
}

// Persist the exact signed envelope in the existing admitted source receipt
// before the transport can see input. Recheck source authority under the
// same lock used for normal policy/approval and peer revocation admission.
func(s *Server)persistFederationIntent(ctx context.Context,c *federationOutbound,req model.ExecutionRequest,op model.Operation,id,binding string)(federation.SignedDelegation,json.RawMessage,error){
 invalid:=errors.New("federated source admission changed")
 s.appMutation.Lock();defer s.appMutation.Unlock()
 if ctx.Err()!=nil{return federation.SignedDelegation{},nil,invalid}
 app,ok:=s.st.GetApp(req.Caller.App);if !ok{return federation.SignedDelegation{},nil,invalid}
 dec:=s.executionPolicy(app,op,req)
 fresh,current,e:=s.resolveFederationOutbound(req,op,app)
 if e!=nil||current!=binding||fresh.(*federationOutbound).route!=c.route||dec.Decision!="allow"||!dec.ApprovalRequired{return federation.SignedDelegation{},nil,invalid}
 rec,ok:=s.st.GetReceipt(id)
 if !ok||rec.App!=app.ID||rec.Operation!=op.Name||rec.ExecutionStatus!=model.ExecInProgress||rec.ProviderEffect!="attempted_unknown"||rec.ApprovalStatus!="approved"||rec.InputHash!=model.RequestFingerprint(req)||rec.IdempotencyKey!=req.IdempotencyKey||rec.PolicyVersion!=policy.Version(app)||rec.ConnectorVersion!=s.connectorVersion(op)||len(rec.FederationEnvelope)!=0||rec.FederationDigest!=""||len(rec.ExecutionAttestation)==0{return federation.SignedDelegation{},nil,invalid}
 a,ok:=s.st.GetApproval(rec.ApprovalID)
 if !ok||a.Status!="approved"||a.ReceiptID!=id||a.RequestDigest!=a.Binding()||a.PolicyVersion!=rec.PolicyVersion||a.ConnectorVersion!=rec.ConnectorVersion||a.ConnectionVersion!=binding||model.RequestFingerprint(a.Request())!=rec.InputHash||!time.Now().Before(a.ExpiresAt){return federation.SignedDelegation{},nil,invalid}
 raw,e:=json.Marshal(req.Input);if e!=nil{return federation.SignedDelegation{},nil,invalid}
 intent:=strings.TrimPrefix(model.Digest([]string{"pul-federation-outgoing-intent-v1",s.federation.ID(),app.ID,req.IdempotencyKey}),"sha256:")
 claims:=federation.SourceAuthorization{PolicyDigest:rec.PolicyVersion,ApprovalDigest:a.RequestDigest,ReceiptDigest:model.Digest(rec.ExecutionAttestation)}
 proof,e:=s.federation.SignAuthorizedDelegation(c.route.To,c.route.Route,intent,raw,claims,time.Now())
 if e!=nil{return federation.SignedDelegation{},nil,invalid}
 encoded,e:=json.Marshal(proof);if e!=nil{return federation.SignedDelegation{},nil,invalid}
 rec.FederationEnvelope=encoded;rec.FederationDigest=model.Digest(json.RawMessage(encoded));rec.Timestamp=time.Now().UTC()
 s.attestReceipt(&rec)
 if len(rec.ExecutionAttestation)==0{return federation.SignedDelegation{},nil,invalid}
 if e=s.st.SaveReceipt(rec);e!=nil{return federation.SignedDelegation{},nil,invalid}
 return proof,raw,nil
}

func(s *Server)invokeFederated(ctx context.Context,c *federationOutbound,req model.ExecutionRequest,op model.Operation,dec model.PolicyDecision,id string,started time.Time,approval,binding string)(model.ExecutionResult,int){
 proof,raw,e:=s.persistFederationIntent(ctx,c,req,op,id,binding)
 if e!=nil{return s.finish(req,op,dec,id,model.ExecFailed,"not_attempted","","federated source admission unavailable",nil,started,approval,409)}
 // Deliberately no production transport wiring yet. Even a positive transport
 // return cannot assert the external effect before authenticated reconciliation.
 encoded,_:=json.Marshal(proof)
 ctx=telemetry.WithFederationCorrelation(ctx,model.Digest(json.RawMessage(encoded)))
 sent:=time.Now()
 _=s.federationDeliver(ctx,c.route.To,proof,raw)
 s.telemetry.RecordContext(ctx,req.Caller.App,id,"connector","uncertain",sent,time.Now())
 return s.finish(req,op,dec,id,model.ExecUncertain,"attempted_unknown","","federated outcome uncertain; reconcile original intent",nil,started,approval,503)
}
