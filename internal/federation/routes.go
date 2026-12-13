package federation

import (
 "encoding/json"
 "sort"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
)

const maxRoutePins=128

type routePins struct {
 Node string `json:"node"`
 Routes []DelegationRoute `json:"routes"`
}

func routePrincipal(r DelegationRoute) string {
 return model.Digest([]string{"pul-federation-principal-v1",r.Peer,r.SourceApp})
}
func routeIdentity(r DelegationRoute) string {
 return model.Digest([]string{"pul-federation-route-v1",r.Peer,r.SourceApp,r.Operation})
}

// InstallRoutes establishes an immutable startup snapshot. Historical pins
// prevent accidental app remapping or credential/contract changes from
// defeating existing per-app durable reservations. Removed routes stay
// inactive but retain their pins. This uses the existing single-owner vault;
// it is not a distributed transaction or rollback-resistant trust ledger.
func(n *Node)InstallRoutes(vault secret.Store,configured []DelegationRoute,now time.Time)error{
 n.mu.Lock();defer n.mu.Unlock()
 if vault==nil||n.routes!=nil||len(configured)>maxRoutePins{return bad}
 key:="federation/route-pins/"+n.id
 raw,exists,e:=vault.Get(key);if e!=nil{return bad}
 stored:=routePins{Node:n.id,Routes:[]DelegationRoute{}}
 if exists{
  stored,e=decodeCanonical[routePins](raw)
  if e!=nil||stored.Node!=n.id||stored.Routes==nil||len(stored.Routes)>maxRoutePins{return bad}
 }
 pins:=map[string]DelegationRoute{}
 owners:=map[string]string{}
 destinations:=map[string]string{}
 add:=func(r DelegationRoute)bool{
  if !validRoute(r)||r.Peer==n.id{return false}
  identity,principal:=routeIdentity(r),routePrincipal(r)
  if prior,ok:=pins[identity];ok&&prior!=r{return false}
  if dest,ok:=owners[principal];ok&&dest!=r.DestinationApp{return false}
  if owner,ok:=destinations[r.DestinationApp];ok&&owner!=principal{return false}
  pins[identity]=r;owners[principal]=r.DestinationApp;destinations[r.DestinationApp]=principal
  return len(pins)<=maxRoutePins
 }
 for _,r:=range stored.Routes{
  if _,dup:=pins[routeIdentity(r)];dup||!add(r){return bad}
 }
 active:=map[DelegationRoute]struct{}{}
 for _,r:=range configured{
  if _,dup:=active[r];dup{return bad}
  peer,ok:=n.trusted(r.Peer,now.Unix());if !ok{return bad}
  exported:=false
  for _,cap:=range peer.capabilities{
   if cap.Name==r.Operation&&cap.Contract==r.Contract&&cap.Version=="legacy-v1"{exported=true;break}
  }
  if !exported||!add(r){return bad}
  active[r]=struct{}{}
 }
 next:=routePins{Node:n.id,Routes:make([]DelegationRoute,0,len(pins))}
 for _,r:=range pins{next.Routes=append(next.Routes,r)}
 sort.Slice(next.Routes,func(i,j int)bool{return routeIdentity(next.Routes[i])<routeIdentity(next.Routes[j])})
 encoded,e:=json.Marshal(next);if e!=nil||len(encoded)>MaxMessage{return bad}
 if !exists||string(encoded)!=string(raw){if e=vault.Put(key,encoded);e!=nil{return bad}}
 n.routes=active;return nil
}

// PrepareInstalledDelegation uses only an operator-installed exact route.
// A later runtime dispatch boundary must recheck trust and local policy.
func(n *Node)PrepareInstalledDelegation(signed SignedDelegation,raw json.RawMessage,op model.Operation,now time.Time)(model.ExecutionRequest,error){
 n.mu.Lock()
 route:=signed.Payload.Route
 _,installed:=n.routes[route]
 n.mu.Unlock()
 if !installed{return model.ExecutionRequest{},bad}
 return n.PrepareDelegation(signed,raw,route,op,now)
}

// PrepareAuthorizedDelegation accepts only a fresh transport envelope with a
// signed source-authorization assertion. The proof is carried in the normal
// request/approval persistence. Only the internal runtime receiver may call it.
func(n *Node)PrepareAuthorizedDelegation(signed SignedDelegation,raw json.RawMessage,op model.Operation,now time.Time)(model.ExecutionRequest,error){
 return n.authorizedRequest(signed,raw,op,now,false)
}
// RevalidateAuthorizedDelegation is for an already persisted local admission.
// The short transport expiry is not a fresh-submission grant; the separate
// signed authorization deadline bounds delayed local approval.
func(n *Node)RevalidateAuthorizedDelegation(signed SignedDelegation,raw json.RawMessage,op model.Operation,now time.Time)(model.ExecutionRequest,error){
 return n.authorizedRequest(signed,raw,op,now,true)
}
func(n *Node)authorizedRequest(signed SignedDelegation,raw json.RawMessage,op model.Operation,now time.Time,delayed bool)(model.ExecutionRequest,error){
 route:=signed.Payload.Route
 n.mu.Lock();_,installed:=n.routes[route];n.mu.Unlock()
 if !installed||!validSourceAuthorization(signed.Payload.Authorization){return model.ExecutionRequest{},bad}
 req,e:=n.prepareDelegation(signed,raw,route,op,now,delayed);if e!=nil{return model.ExecutionRequest{},e}
 proof,e:=json.Marshal(signed);if e!=nil||len(proof)>MaxMessage{return model.ExecutionRequest{},bad}
 req.FederationProof=proof;return req,nil
}

func ParseInboundRoutes(raw []byte)([]DelegationRoute,error){
 rows,e:=decodeCanonical[[]DelegationRoute](raw);if e!=nil||rows==nil||len(rows)>maxRoutePins{return nil,bad};return rows,nil
}
func ParseOutboundRoutes(raw []byte)([]OutboundRoute,error){
 rows,e:=decodeCanonical[[]OutboundRoute](raw);if e!=nil||rows==nil||len(rows)>maxRoutePins{return nil,bad};return rows,nil
}
// ExecutionRoutes returns startup snapshots only; never enables dispatch.
func(n *Node)ExecutionRoutes()([]DelegationRoute,[]OutboundRoute,bool){
 n.mu.Lock();defer n.mu.Unlock()
 if n.routes==nil||n.outboundRoutes==nil||n.revocations==nil||len(n.routes)+len(n.outboundRoutes)==0{return nil,nil,false}
 in:=make([]DelegationRoute,0,len(n.routes));out:=make([]OutboundRoute,0,len(n.outboundRoutes))
 for r:=range n.routes{in=append(in,r)};for _,r:=range n.outboundRoutes{out=append(out,r)}
 return in,out,true
}
