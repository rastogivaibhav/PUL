package server

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "net/http"
 "time"

 "github.com/vaibhav/pul/internal/federation"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/signedevidence"
 "github.com/vaibhav/pul/internal/sqlstore"
)

// EnableFederationExecution is a startup-only, explicit opt-in. No route
// files means discovery-only; missing durable trust/evidence/credentials
// fails closed rather than silently activating a weaker execution profile.
func(s *Server)EnableFederationExecution(authority string)(http.Handler,error){
 bad:=errors.New("federation execution configuration unavailable")
 if s.federation==nil||s.federationExecution||s.federationDeliver!=nil||s.connections==nil||s.evidenceSigner==nil||!federation.ValidAuthority(authority){return nil,bad}
 if _,ok:=s.st.(*sqlstore.Store);!ok{return nil,bad}
 inbound,outbound,ok:=s.federation.ExecutionRoutes();if !ok{return nil,bad}
 for _,r:=range inbound{
  app,ok:=s.st.GetApp(r.DestinationApp);op,opOK:=findOp(s.reg.Operations(),r.Operation)
  if !ok||!opOK||!federationApp(app.ID)||federation.IsOutboundConnection(r.Connection)||app.Status!="active"||app.Environment!=r.Environment||model.Digest(op)!=r.Contract{return nil,bad}
  if _,e:=s.connections.RecordingBinding(r.Connection,app,op);e!=nil{return nil,bad}
 }
 for _,r:=range outbound{
  app,ok:=s.st.GetApp(r.Route.SourceApp);op,opOK:=findOp(s.reg.Operations(),r.Route.Operation)
  if !ok||!opOK||federationApp(app.ID)||app.Status!="active"||app.TokenHash==""||app.Environment!=r.LocalEnvironment||model.Digest(op)!=r.Route.Contract{return nil,bad}
  if _,_,e:=s.federation.OutboundRoute(app.ID,r.LocalConnection,app.Environment,op,time.Now());e!=nil{return nil,bad}
 }
 s.federationDeliver=s.federation.Deliver;s.federationExecution=true
 return s.federation.HandlerWithExecution(authority,func(ctx context.Context,proof federation.SignedDelegation,input json.RawMessage){_,_=s.acceptFederated(ctx,proof,input)},s.federationObservation),nil
}
func(s *Server)federationObservation(q federation.StatusLookup)federation.Observation{
 unavailable:=federation.Observation{Status:"unavailable",Effect:"unknown"}
 if !s.federationExecution||!federationApp(q.Route.DestinationApp)||!federationKey(q.IdempotencyKey){return unavailable}
 rec,ok:=s.st.ReceiptForIdempotency(q.Route.DestinationApp,q.IdempotencyKey)
 if !ok||rec.App!=q.Route.DestinationApp||rec.Operation!=q.Route.Operation||rec.Connection!=q.Route.Connection||rec.Mode!="live"||rec.FederationDigest!=q.DelegationDigest||len(rec.ExecutionAttestation)==0{return unavailable}
 proof,e:=signedevidence.Parse(rec.ExecutionAttestation)
 if e!=nil||proof.Manifest.Purpose!=signedevidence.ExecutionPurpose||len(proof.Receipts)!=1{return unavailable}
 expected,_:=json.Marshal(evidenceProjection(s.safeReceipt(rec)));actual,_:=json.Marshal(proof.Receipts[0].Receipt)
 if !bytes.Equal(expected,actual){return unavailable}
 return federation.Observation{Status:string(rec.ExecutionStatus),Effect:rec.ProviderEffect,ReceiptID:rec.ID,EvidenceDigest:model.Digest(rec.ExecutionAttestation)}
}
// Reconciliation is deliberately read-only. The local uncertain receipt is
// not rewritten as a confirmed provider outcome based on a peer assertion.
func(s *Server)reconcileFederation(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 id:=r.PathValue("id");rec,found:=s.st.GetReceipt(id)
 if !s.federationExecution||!executionID.MatchString(id)||!found||app!=""&&app!=rec.App||len(rec.FederationEnvelope)==0||rec.FederationDigest!=model.Digest(rec.FederationEnvelope){write(w,404,map[string]string{"error":"federated execution unavailable"});return}
 proof,e:=federation.ParseSignedDelegation(rec.FederationEnvelope)
 if e!=nil||proof.Payload.Route.SourceApp!=rec.App||proof.Payload.Route.Operation!=rec.Operation||proof.Payload.Route.Peer!=s.federation.ID(){write(w,409,map[string]string{"error":"stored delegation unavailable"});return}
 observation,e:=s.federation.QueryStatus(r.Context(),proof)
 if e!=nil{write(w,503,map[string]string{"error":"remote observation unavailable; do not retransmit execution"});return}
 write(w,200,map[string]any{"sourceReceipt":rec.ID,"sourceStatus":rec.ExecutionStatus,"sourceEffect":rec.ProviderEffect,"remote":observation})
}

 // Historical envelope export is local, scoped, read-only and independent of
 // current peer trust. Verification still requires external keys and heads.
 func(s *Server)exportFederationEnvelope(w http.ResponseWriter,r *http.Request){
  app,ok:=s.receiptScope(w,r);if !ok{return}
  id:=r.PathValue("id");rec,found:=s.st.GetReceipt(id)
  if !executionID.MatchString(id)||!found||app!=""&&app!=rec.App||len(rec.FederationEnvelope)==0||rec.FederationDigest!=model.Digest(rec.FederationEnvelope){write(w,404,map[string]string{"error":"federated execution unavailable"});return}
  proof,e:=federation.ParseSignedDelegation(rec.FederationEnvelope)
  if e!=nil||proof.Payload.Route.SourceApp!=rec.App||proof.Payload.Route.Operation!=rec.Operation{write(w,409,map[string]string{"error":"stored delegation unavailable"});return}
  w.Header().Set("Cache-Control","no-store");write(w,200,proof)
 }
