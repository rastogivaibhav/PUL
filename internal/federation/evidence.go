package federation

import (
 "crypto/ed25519"
 "encoding/json"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/signedevidence"
)

// EvidenceTrust is supplied independently by the verifier. Never trust
// identities or evidence keys merely because a peer supplies them.
type EvidenceTrust struct {
 SourceRuntime ed25519.PublicKey
 DestinationRuntime ed25519.PublicKey
 SourceEvidence ed25519.PublicKey
 DestinationEvidence ed25519.PublicKey
}
type LinkedEvidence struct {
 DelegationDigest string `json:"delegationDigest"`
 SourceStatus string `json:"sourceStatus"`
 SourceEffect string `json:"sourceEffect"`
 DestinationStatus string `json:"destinationStatus"`
 DestinationEffect string `json:"destinationEffect"`
}
// VerifyLinkedEvidence verifies historical signatures and linkage, not
// current peer trust, trusted wall-clock time, policy correctness, or
// actual provider effects. The caller must obtain both heads independently.
func VerifyLinkedEvidence(proof SignedDelegation,source,destination signedevidence.History,trust EvidenceTrust,sourceHead,destinationHead string)(LinkedEvidence,error){
 empty:=LinkedEvidence{}
 keys:=map[string]bool{}
 for _,key:=range []ed25519.PublicKey{trust.SourceRuntime,trust.DestinationRuntime,trust.SourceEvidence,trust.DestinationEvidence}{
  if len(key)!=ed25519.PublicKeySize{return empty,bad}
  id:=Identity(key);if keys[id]{return empty,bad};keys[id]=true
 }
 p:=proof.Payload
 if p.Version!=1||p.Route.Peer!=Identity(trust.SourceRuntime)||p.To!=Identity(trust.DestinationRuntime)||!validRoute(p.Route)||!noncePattern.MatchString(p.Intent)||!digestPattern.MatchString(p.InputDigest)||p.Issued<=0||p.Expires!=p.Issued+ttl||p.AuthorizeUntil!=p.Issued+authorizationTTL||!validSourceAuthorization(p.Authorization)||!verify(trust.SourceRuntime,p,delegationDomain,proof.Signature){return empty,bad}
 if signedevidence.VerifyHistory(source,map[string]ed25519.PublicKey{Identity(trust.SourceEvidence):trust.SourceEvidence},sourceHead)!=nil||
 signedevidence.VerifyHistory(destination,map[string]ed25519.PublicKey{Identity(trust.DestinationEvidence):trust.DestinationEvidence},destinationHead)!=nil{return empty,bad}
 encoded,e:=json.Marshal(proof);if e!=nil{return empty,bad};digest:=model.Digest(json.RawMessage(encoded))
 principal:=func(app string)string{return signedevidence.Digest([]byte("pul-principal-v1\x00"+app))}
 inspect:=func(h signedevidence.History,app string)([]signedevidence.Receipt,error){
  rows:=make([]signedevidence.Receipt,0,len(h.Proofs))
  for _,raw:=range h.Proofs{
   b,e:=signedevidence.Parse(raw);if e!=nil||len(b.Receipts)!=1{return nil,bad}
   r:=b.Receipts[0].Receipt
   if r.Principal!=principal(app)||r.Operation!=p.Route.Operation||r.Mode!="live"||len(rows)>0&&r.RequestDigest!=rows[0].RequestDigest{return nil,bad}
   rows=append(rows,r)
  }
  return rows,nil
 }
 s,e:=inspect(source,p.Route.SourceApp);if e!=nil{return empty,bad}
 d,e:=inspect(destination,p.Route.DestinationApp);if e!=nil{return empty,bad}
 found:=false;linked:=false
 for i,r:=range s{
  if !found{
   if r.FederationDigest!=""{return empty,bad}
   if model.Digest(source.Proofs[i])==p.Authorization.ReceiptDigest{
    if r.PolicyDecision!="allow"||r.PolicyVersion!=p.Authorization.PolicyDigest||r.ApprovalStatus!="approved"||r.Status!="in_progress"||r.ProviderEffect!="attempted_unknown"||r.ApprovalDigest==""{return empty,bad}
    found=true
   }
  }else{
   if r.FederationDigest!=digest||r.PolicyVersion!=p.Authorization.PolicyDigest{return empty,bad}
   linked=true
  }
 }
 if !found||!linked{return empty,bad}
 for _,r:=range d{if r.FederationDigest!=digest{return empty,bad}}
 lastS,lastD:=s[len(s)-1],d[len(d)-1]
 return LinkedEvidence{digest,lastS.Status,lastS.ProviderEffect,lastD.Status,lastD.ProviderEffect},nil
}
