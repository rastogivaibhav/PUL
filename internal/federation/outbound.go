package federation

import (
 "encoding/json"
 "sort"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
)

// OutboundRoute maps a reserved source connection selector to a single exact
// receiver route. It has no local provider token or ambient credential.
type OutboundRoute struct {
 To string `json:"to"`
 Route DelegationRoute `json:"route"`
 LocalConnection string `json:"localConnection"`
 LocalEnvironment string `json:"localEnvironment"`
}
type outboundPins struct {
 Node string `json:"node"`
 Routes []OutboundRoute `json:"routes"`
}
func IsOutboundConnection(id string)bool{
 _,suffix,ok:=strings.Cut(id,":");return ok&&strings.HasPrefix(suffix,"f21-route-")
}
func validOutbound(r OutboundRoute,id string)bool{
 return ValidID(r.To)&&r.To!=id&&validRoute(r.Route)&&r.Route.Peer==id&&
 !strings.HasPrefix(r.Route.SourceApp,"f21-peer-")&&strings.HasPrefix(r.Route.DestinationApp,"f21-peer-")&&
 delegationConnection.MatchString(r.LocalConnection)&&IsOutboundConnection(r.LocalConnection)&&
 !IsOutboundConnection(r.Route.Connection)&&delegationName.MatchString(r.LocalEnvironment)
}
func(n *Node)InstallOutboundRoutes(vault secret.Store,configured []OutboundRoute,ops []model.Operation,now time.Time)error{
 n.mu.Lock();defer n.mu.Unlock()
 if vault==nil||n.outboundRoutes!=nil||len(configured)>maxRoutePins{return bad}
 key:="federation/outbound-pins/"+n.id
 raw,exists,e:=vault.Get(key);if e!=nil{return bad}
 stored:=outboundPins{Node:n.id,Routes:[]OutboundRoute{}}
 if exists{stored,e=decodeCanonical[outboundPins](raw);if e!=nil||stored.Node!=n.id||stored.Routes==nil||len(stored.Routes)>maxRoutePins{return bad}}
 pins:=map[string]OutboundRoute{}
 for _,r:=range stored.Routes{if !validOutbound(r,n.id){return bad};if _,ok:=pins[r.LocalConnection];ok{return bad};pins[r.LocalConnection]=r}
 active:=map[string]OutboundRoute{}
 for _,r:=range configured{
  if !validOutbound(r,n.id){return bad}
  if _,ok:=active[r.LocalConnection];ok{return bad}
  if _,ok:=n.trusted(r.To,now.Unix());!ok{return bad}
  if prior,ok:=pins[r.LocalConnection];ok&&prior!=r{return bad}
  matches:=0
  for _,op:=range ops{if op.Name==r.Route.Operation&&op.ExecutionMode=="native"&&op.Version=="legacy-v1"&&model.Digest(op)==r.Route.Contract&&strings.HasPrefix(r.LocalConnection,op.Provider+":")&&strings.HasPrefix(r.Route.Connection,op.Provider+":"){matches++}}
  if matches!=1{return bad}
  pins[r.LocalConnection]=r;active[r.LocalConnection]=r
 }
 if len(pins)>maxRoutePins{return bad}
 next:=outboundPins{Node:n.id,Routes:make([]OutboundRoute,0,len(pins))}
 for _,r:=range pins{next.Routes=append(next.Routes,r)}
 sort.Slice(next.Routes,func(i,j int)bool{return next.Routes[i].LocalConnection<next.Routes[j].LocalConnection})
 encoded,e:=json.Marshal(next);if e!=nil||len(encoded)>MaxMessage{return bad}
 if !exists||string(encoded)!=string(raw){if e=vault.Put(key,encoded);e!=nil{return bad}}
 n.outboundRoutes=active;return nil
}
func(n *Node)OutboundRoute(app,connection,environment string,op model.Operation,now time.Time)(OutboundRoute,string,error){
 n.mu.Lock();defer n.mu.Unlock()
 r,ok:=n.outboundRoutes[connection]
 if !ok||r.Route.SourceApp!=app||r.LocalEnvironment!=environment||r.Route.Operation!=op.Name||r.Route.Contract!=model.Digest(op)||op.ExecutionMode!="native"||op.Version!="legacy-v1"{return OutboundRoute{},"",bad}
 if _,ok=n.trusted(r.To,now.Unix());!ok{return OutboundRoute{},"",bad}
 return r,model.Digest([]any{"pul-federation-outbound-route-v1",n.id,r}),nil
}
