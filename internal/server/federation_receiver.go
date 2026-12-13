package server

import (
 "context"
 "encoding/json"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/federation"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/telemetry"
)

// Reserve a namespace for peer-only principals even when federation is
// disabled or a route is removed. No bearer, legacy tokenless or local MCP
// caller may impersonate a receiver. Operators provision these dedicated apps
// and their named connections; no application may grant itself this role.
func federationApp(id string)bool{return strings.HasPrefix(id,"f21-peer-")}
func federationKey(key string)bool{return strings.HasPrefix(key,"f21-")}

func(s *Server)validFederationRequest(req model.ExecutionRequest,delayed bool)bool{
 if len(req.FederationProof)==0{return !federationApp(req.Caller.App)&&!federationKey(req.IdempotencyKey)}
 if s.federation==nil||!federationApp(req.Caller.App)||!federationKey(req.IdempotencyKey)||req.Connection==""||federation.IsOutboundConnection(req.Connection)||req.Mode!="live"||req.FixtureNamespace!=""||req.Caller.Agent!=""||req.Caller.User!=""{return false}
 signed,e:=federation.ParseSignedDelegation(req.FederationProof);if e!=nil{return false}
 raw,e:=json.Marshal(req.Input);if e!=nil{return false}
 op,ok:=findOp(s.reg.Operations(),req.Operation);if !ok{return false}
 var expected model.ExecutionRequest
 if delayed{expected,e=s.federation.RevalidateAuthorizedDelegation(signed,raw,op,time.Now())}else{expected,e=s.federation.PrepareAuthorizedDelegation(signed,raw,op,time.Now())}
 return e==nil&&expected.IdempotencyKey==req.IdempotencyKey&&model.RequestFingerprint(expected)==model.RequestFingerprint(req)
}

// acceptFederated is an internal integration seam, deliberately not registered
// as a public handler. Remote dispatch remains disabled until source runtime
// governance, authenticated reconciliation and linked evidence are qualified.
// The existing execution pipeline performs destination policy, named credential
// resolution, durable reservation, local approval and provider admission.
func(s *Server)acceptFederated(ctx context.Context,signed federation.SignedDelegation,raw json.RawMessage)(model.ExecutionResult,int){
 denied:=model.ExecutionResult{Status:model.ExecFailed,ProviderEffect:"not_attempted",Error:"federation admission unavailable"}
 if s.federation==nil||s.connections==nil{return denied,403}
 op,ok:=findOp(s.reg.Operations(),signed.Payload.Route.Operation);if !ok{return denied,403}
 req,e:=s.federation.PrepareAuthorizedDelegation(signed,raw,op,time.Now());if e!=nil||!federationApp(req.Caller.App){return denied,403}
 return s.executeWithIdempotency(telemetry.WithFederationCorrelation(ctx,model.Digest(req.FederationProof)),req,time.Now())
}
