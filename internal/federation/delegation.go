package federation

import (
 "bytes"
 "encoding/json"
 "regexp"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

const delegationDomain = "pul-federation-delegation-v1"
const maxDelegationInput = 32 << 10
const authorizationTTL = 900

// SourceAuthorization is a signed assertion by the sending runtime, not
// evidence that its policy was correctly evaluated. The receiver still runs
// its own independent policy and approval checks.
type SourceAuthorization struct {
 PolicyDigest string `json:"policyDigest"`
 ApprovalDigest string `json:"approvalDigest"`
 ReceiptDigest string `json:"receiptDigest"`
}
func validSourceAuthorization(a *SourceAuthorization)bool{return a!=nil&&digestPattern.MatchString(a.PolicyDigest)&&digestPattern.MatchString(a.ApprovalDigest)&&digestPattern.MatchString(a.ReceiptDigest)}

var delegationName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$")
var delegationConnection = regexp.MustCompile("^[a-z][a-z0-9_]{0,39}:[a-z][a-z0-9_-]{0,63}$")

// DelegationRoute is an exact, locally configured mapping. It is not a
// substitute for either runtime's application policy or human approval.
// The receiving runtime must never construct its trusted route from a request.
type DelegationRoute struct {
 Peer string `json:"peer"`
 SourceApp string `json:"sourceApp"`
 DestinationApp string `json:"destinationApp"`
 Operation string `json:"operation"`
 Contract string `json:"contract"`
 Connection string `json:"connection"`
 Environment string `json:"environment"`
}
type DelegationPayload struct {
 Version int `json:"version"`
 To string `json:"to"`
 Route DelegationRoute `json:"route"`
 Intent string `json:"intent"`
 InputDigest string `json:"inputDigest"`
 Issued int64 `json:"issued"`
 Expires int64 `json:"expires"`
 Authorization *SourceAuthorization `json:"authorization,omitempty"`
 AuthorizeUntil int64 `json:"authorizeUntil,omitempty"`
}
type SignedDelegation struct {
 Payload DelegationPayload `json:"payload"`
 Signature string `json:"signature"`
}

func validRoute(r DelegationRoute) bool {
 return ValidID(r.Peer)&&delegationName.MatchString(r.SourceApp)&&delegationName.MatchString(r.DestinationApp)&&operationPattern.MatchString(r.Operation)&&digestPattern.MatchString(r.Contract)&&delegationConnection.MatchString(r.Connection)&&delegationName.MatchString(r.Environment)
}

// Require canonical, bounded object input matching the runtime's existing
// JSON representation. Re-encoding rejects duplicate keys, ambiguous numeric
// representations, unknown trailing data and lossy number conversions.
func delegationInput(raw json.RawMessage)(map[string]any,string,error){
 if len(raw)==0||len(raw)>maxDelegationInput{return nil,"",bad}
 var input map[string]any
 if json.Unmarshal(raw,&input)!=nil||input==nil{return nil,"",bad}
 encoded,e:=json.Marshal(input);var compact bytes.Buffer
 if e!=nil||json.Compact(&compact,raw)!=nil||!bytes.Equal(encoded,compact.Bytes()){return nil,"",bad}
 return input,model.Digest(input),nil
}

// SignDelegation authenticates the exact transport intent. It does not
// authorize sending data or dispatch: callers must first enforce source policy
// and approval. No HTTP endpoint or runtime caller is enabled by this slice.
func(n *Node)SignDelegation(to string,route DelegationRoute,intent string,input json.RawMessage,now time.Time)(SignedDelegation,error){
 return n.signDelegation(to,route,intent,input,nil,now)
}
// SignAuthorizedDelegation is only for a source runtime after durable local
// authorization. It is a signing primitive; no network action is performed.
func(n *Node)SignAuthorizedDelegation(to string,route DelegationRoute,intent string,input json.RawMessage,claims SourceAuthorization,now time.Time)(SignedDelegation,error){
 if !validSourceAuthorization(&claims){return SignedDelegation{},bad}
 return n.signDelegation(to,route,intent,input,&claims,now)
}
func(n *Node)signDelegation(to string,route DelegationRoute,intent string,input json.RawMessage,claims *SourceAuthorization,now time.Time)(SignedDelegation,error){
 _,digest,e:=delegationInput(input);if e!=nil{return SignedDelegation{},bad}
 n.mu.Lock();defer n.mu.Unlock()
 ts:=now.Unix()
 if _,ok:=n.trusted(to,ts);!ok||route.Peer!=n.id||!validRoute(route)||!noncePattern.MatchString(intent){return SignedDelegation{},bad}
 payload:=DelegationPayload{Version:1,To:to,Route:route,Intent:intent,InputDigest:digest,Issued:ts,Expires:ts+ttl}
 if claims!=nil{payload.Authorization=claims;payload.AuthorizeUntil=ts+authorizationTTL}
 sig,e:=sign(n.key,payload,delegationDomain);if e!=nil{return SignedDelegation{},bad}
 return SignedDelegation{Payload:payload,Signature:sig},nil
}

// PrepareDelegation is a non-dispatching transport validator. The exact route
// and operation must originate from the receiver's trusted local configuration
// and registry. Its output MUST still enter the normal policy, credential,
// approval and durable execution path. Calling it does not reserve or consume
// an intent and does not authorize any provider effect.
func(n *Node)PrepareDelegation(signed SignedDelegation,raw json.RawMessage,route DelegationRoute,op model.Operation,now time.Time)(model.ExecutionRequest,error){
 return n.prepareDelegation(signed,raw,route,op,now,false)
}
func(n *Node)prepareDelegation(signed SignedDelegation,raw json.RawMessage,route DelegationRoute,op model.Operation,now time.Time,delayed bool)(model.ExecutionRequest,error){
 input,digest,e:=delegationInput(raw);if e!=nil{return model.ExecutionRequest{},bad}
 n.mu.Lock();defer n.mu.Unlock()
 p:=signed.Payload;ts:=now.Unix()
 peer,ok:=n.trusted(route.Peer,ts)
 fresh:=p.Issued>=ts-ttl&&ts<p.Expires
 if p.Authorization==nil {if p.AuthorizeUntil!=0||delayed{return model.ExecutionRequest{},bad}}else{
  if !validSourceAuthorization(p.Authorization)||p.AuthorizeUntil!=p.Issued+authorizationTTL||ts>=p.AuthorizeUntil{return model.ExecutionRequest{},bad}
  if delayed{fresh=true}
 }
 if !ok||!validRoute(route)||p.Route!=route||p.Version!=1||p.To!=n.id||route.Peer==n.id||!noncePattern.MatchString(p.Intent)||p.InputDigest!=digest||!fresh||p.Issued>ts+skew||p.Expires!=p.Issued+ttl||!verify(peer.public,p,delegationDomain,signed.Signature){return model.ExecutionRequest{},bad}
 if op.Name!=route.Operation||op.ExecutionMode!="native"||op.Version!="legacy-v1"||model.Digest(op)!=route.Contract{return model.ExecutionRequest{},bad}
 exported:=false
 for _,cap:=range peer.capabilities{if cap.Name==op.Name&&cap.Contract==route.Contract&&cap.Version==op.Version{exported=true;break}}
 if !exported{return model.ExecutionRequest{},bad}
 // Stable across refreshed signatures and changed request payloads, so the
 // existing per-app store can detect input/operation conflicts. Destination
 // app remapping must be prevented durably before exposing remote execution.
 key:=model.Digest([]string{"pul-federated-intent-v1",route.Peer,n.id,route.SourceApp,p.Intent})
 if !digestPattern.MatchString(key){return model.ExecutionRequest{},bad}
 return model.ExecutionRequest{Caller:model.Caller{App:route.DestinationApp},Operation:op.Name,OperationVersion:op.Version,Connection:route.Connection,Environment:route.Environment,Mode:"live",Input:input,IdempotencyKey:"f21-"+strings.TrimPrefix(key,"sha256:")},nil
}

// ParseSignedDelegation rejects alternate encodings before trust evaluation.
// Successful parsing is not authentication or authorization.
func ParseSignedDelegation(raw []byte)(SignedDelegation,error){
 return decodeCanonical[SignedDelegation](raw)
}
