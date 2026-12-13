package federation

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "encoding/json"
 "io"
 "net/http"
 "regexp"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/outbound"
 "github.com/vaibhav/pul/internal/signedevidence"
)

const ExecutionPath="/v1/federation/execute"
const StatusPath="/v1/federation/status"
const statusDomain="pul-federation-status-request-v1"
const observationDomain="pul-federation-observation-v1"
var receiptIDPattern=regexp.MustCompile("^rec_[0-9]{1,20}$")

type ExecutionMessage struct {
 Proof SignedDelegation `json:"proof"`
 Input json.RawMessage `json:"input"`
}
type StatusPayload struct {
 Challenge Challenge `json:"challenge"`
 Route DelegationRoute `json:"route"`
 Intent string `json:"intent"`
 DelegationDigest string `json:"delegationDigest"`
}
type StatusQuery struct {
 Payload StatusPayload `json:"payload"`
 Signature string `json:"signature"`
}
// StatusLookup is constructed only from authenticated messages and exact
// installed routes, not caller-provided receipt IDs or app credentials.
type StatusLookup struct {
 Route DelegationRoute
 IdempotencyKey string
 DelegationDigest string
}
type Observation struct {
 Status string `json:"status"`
 Effect string `json:"effect"`
 ReceiptID string `json:"receiptId,omitempty"`
 EvidenceDigest string `json:"evidenceDigest,omitempty"`
}
type ObservationPayload struct {
 Version int `json:"version"`
 From string `json:"from"`
 To string `json:"to"`
 RequestDigest string `json:"requestDigest"`
 DelegationDigest string `json:"delegationDigest"`
 ObservedAt int64 `json:"observedAt"`
 Expires int64 `json:"expires"`
 Observation Observation `json:"observation"`
}
type SignedObservation struct {
 Payload ObservationPayload `json:"payload"`
 Signature string `json:"signature"`
}
func unavailable()Observation{return Observation{Status:"unavailable",Effect:"unknown"}}
func validObservation(o Observation)bool{
 if o.Status=="unavailable"{return o==unavailable()}
 if !receiptIDPattern.MatchString(o.ReceiptID)||!digestPattern.MatchString(o.EvidenceDigest){return false}
 switch o.Status{
 case "approval_required","rejected","expired","cancelled":return o.Effect=="not_attempted"
 case "completed":return o.Effect=="confirmed_success"
 case "uncertain":return o.Effect=="attempted_unknown"
 case "in_progress":return o.Effect=="attempted_unknown"||o.Effect=="not_attempted"
 case "failed":return o.Effect=="not_attempted"||o.Effect=="confirmed_failure"||o.Effect=="none_simulated"
 default:return false
 }
}
func proofDigest(proof SignedDelegation)string{
 b,e:=json.Marshal(proof);if e!=nil{return ""};return model.Digest(json.RawMessage(b))
}
func(n *Node)lookup(route DelegationRoute,intent,digest string)StatusLookup{
 key:=model.Digest([]string{"pul-federated-intent-v1",route.Peer,n.id,route.SourceApp,intent})
 return StatusLookup{Route:route,IdempotencyKey:"f21-"+strings.TrimPrefix(key,"sha256:"),DelegationDigest:digest}
}
func(n *Node)installedPeer(route DelegationRoute,ts int64)(trust,bool){
 if _,ok:=n.routes[route];!ok||!validRoute(route)||route.Peer==n.id||!strings.HasPrefix(route.DestinationApp,"f21-peer-")||IsOutboundConnection(route.Connection){return trust{},false}
 peer,ok:=n.trusted(route.Peer,ts);if !ok{return trust{},false}
 for _,cap:=range peer.capabilities{if cap.Name==route.Operation&&cap.Contract==route.Contract&&cap.Version=="legacy-v1"{return peer,true}}
 return trust{},false
}
func(n *Node)admitExecution(message ExecutionMessage,now time.Time)(StatusLookup,error){
 _,digest,e:=delegationInput(message.Input);if e!=nil{return StatusLookup{},bad}
 p:=message.Proof.Payload;ts:=now.Unix()
 n.mu.Lock();defer n.mu.Unlock()
 peer,ok:=n.installedPeer(p.Route,ts)
 if !ok||p.Version!=1||p.To!=n.id||!noncePattern.MatchString(p.Intent)||p.InputDigest!=digest||p.Issued<ts-ttl||p.Issued>ts+skew||p.Expires!=p.Issued+ttl||ts>=p.Expires||p.AuthorizeUntil!=p.Issued+authorizationTTL||ts>=p.AuthorizeUntil||!validSourceAuthorization(p.Authorization)||!verify(peer.public,p,delegationDomain,message.Proof.Signature){return StatusLookup{},bad}
 return n.lookup(p.Route,p.Intent,proofDigest(message.Proof)),nil
}
func(n *Node)admitStatus(query StatusQuery,now time.Time)(StatusLookup,error){
 n.mu.Lock();defer n.mu.Unlock()
 p:=query.Payload;c:=p.Challenge;ts:=now.Unix()
 peer,ok:=n.installedPeer(p.Route,ts)
 if !ok||c.From!=p.Route.Peer||c.To!=n.id||!validChallenge(c,ts)||!noncePattern.MatchString(p.Intent)||!digestPattern.MatchString(p.DelegationDigest)||!verify(peer.public,p,statusDomain,query.Signature){return StatusLookup{},bad}
 for k,expires:=range n.seen{if expires<=ts{delete(n.seen,k)}}
 key:="status:"+c.From+":"+c.Nonce
 if _,ok:=n.seen[key];ok||len(n.seen)>=maxReplay{return StatusLookup{},bad}
 n.seen[key]=c.Expires
 return n.lookup(p.Route,p.Intent,p.DelegationDigest),nil
}
// Historical status is read-only: the original authorization may have
// expired, but the current peer and exact outgoing route must still be valid.
func(n *Node)sourceProof(proof SignedDelegation,now time.Time,fresh bool)(trust,error){
 n.mu.Lock();defer n.mu.Unlock()
 p:=proof.Payload;ts:=now.Unix()
 peer,ok:=n.trusted(p.To,ts)
 if !ok||p.Version!=1||p.Route.Peer!=n.id||!validRoute(p.Route)||!noncePattern.MatchString(p.Intent)||!digestPattern.MatchString(p.InputDigest)||p.Issued<=0||p.Issued>ts+skew||p.Expires!=p.Issued+ttl||p.AuthorizeUntil!=p.Issued+authorizationTTL||!validSourceAuthorization(p.Authorization)||fresh&&ts>=p.Expires||!verify(n.key.Public().(ed25519.PublicKey),p,delegationDomain,proof.Signature){return trust{},bad}
 for _,r:=range n.outboundRoutes{if r.To==p.To&&r.Route==p.Route{return peer,nil}}
 return trust{},bad
}
func(n *Node)statusQuery(proof SignedDelegation,now time.Time)(StatusQuery,error){
 if _,e:=n.sourceProof(proof,now,false);e!=nil{return StatusQuery{},bad}
 req,e:=n.challenge(proof.Payload.To,now);if e!=nil{return StatusQuery{},bad}
 p:=StatusPayload{Challenge:req.Payload,Route:proof.Payload.Route,Intent:proof.Payload.Intent,DelegationDigest:proofDigest(proof)}
 sig,e:=sign(n.key,p,statusDomain);if e!=nil{return StatusQuery{},bad}
 return StatusQuery{p,sig},nil
}
func(n *Node)signObservation(to string,raw []byte,digest string,expires int64,o Observation,now time.Time)(SignedObservation,error){
 n.mu.Lock();defer n.mu.Unlock()
 ts:=now.Unix();peer,ok:=n.trusted(to,ts)
 if !ok||!digestPattern.MatchString(digest)||ts>=expires||!validObservation(o){return SignedObservation{},bad}
 p:=ObservationPayload{Version:1,From:n.id,To:to,RequestDigest:signedevidence.Digest(raw),DelegationDigest:digest,ObservedAt:ts,Expires:min(expires,peer.peer.Expires),Observation:o}
 sig,e:=sign(n.key,p,observationDomain);return SignedObservation{p,sig},e
}
func(n *Node)verifyObservation(peerID string,raw []byte,digest string,expires int64,reply SignedObservation,now time.Time)(Observation,error){
 n.mu.Lock();defer n.mu.Unlock()
 ts:=now.Unix();peer,ok:=n.trusted(peerID,ts);p:=reply.Payload
 if !ok||p.Version!=1||p.From!=peerID||p.To!=n.id||p.RequestDigest!=signedevidence.Digest(raw)||p.DelegationDigest!=digest||p.ObservedAt<ts-ttl||p.ObservedAt>ts+skew||p.Expires>expires||ts>=p.Expires||!validObservation(p.Observation)||!verify(peer.public,p,observationDomain,reply.Signature){return Observation{},bad}
 return p.Observation,nil
}
// HandlerWithExecution is opt-in. The runtime supplies its existing governed
// execution and receipt lookup callbacks; no provider output crosses here.
func(n *Node)HandlerWithExecution(authority string,execute func(context.Context,SignedDelegation,json.RawMessage),lookup func(StatusLookup)Observation)http.Handler{
 discovery:=n.Handler(authority)
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!=ExecutionPath&&r.URL.Path!=StatusPath{discovery.ServeHTTP(w,r);return}
  w.Header().Set("Cache-Control","no-store")
  if execute==nil||lookup==nil||r.Method!="POST"||r.URL.RawPath!=""||r.URL.RawQuery!=""||r.URL.ForceQuery{w.WriteHeader(404);return}
  if r.TLS==nil||r.TLS.Version<0x0303||r.Host!=authority||len(r.Header.Values("Content-Type"))!=1||r.Header.Get("Content-Type")!="application/json"{w.WriteHeader(400);return}
  for _,name:=range []string{"Origin","Authorization","Cookie","Content-Encoding","X-PUL-App","X-PUL-App-Token","X-PUL-Admin-Token","Forwarded","X-Forwarded-For","X-Forwarded-Host","X-Forwarded-Proto"}{if len(r.Header.Values(name))!=0{w.WriteHeader(400);return}}
  if !n.admit(time.Now()){w.WriteHeader(429);return}
  select{case n.slots<-struct{}{}:defer func(){<-n.slots}();default:w.WriteHeader(429);return}
  raw,e:=io.ReadAll(http.MaxBytesReader(w,r.Body,MaxMessage));if e!=nil{w.WriteHeader(413);return}
  var q StatusLookup;var expires int64
  if r.URL.Path==ExecutionPath{
   msg,e:=decodeCanonical[ExecutionMessage](raw);if e!=nil{w.WriteHeader(400);return}
   q,e=n.admitExecution(msg,time.Now());if e!=nil{w.WriteHeader(403);return}
   expires=msg.Proof.Payload.Expires
   execute(r.Context(),msg.Proof,msg.Input)
  }else{
   msg,e:=decodeCanonical[StatusQuery](raw);if e!=nil{w.WriteHeader(400);return}
   q,e=n.admitStatus(msg,time.Now());if e!=nil{w.WriteHeader(403);return}
   expires=msg.Payload.Challenge.Expires
  }
  o:=lookup(q);if !validObservation(o){o=unavailable()}
  reply,e:=n.signObservation(q.Route.Peer,raw,q.DelegationDigest,expires,o,time.Now());if e!=nil{w.WriteHeader(403);return}
  encoded,e:=json.Marshal(reply);if e!=nil||len(encoded)>MaxMessage{w.WriteHeader(503);return}
  w.Header().Set("Content-Type","application/json");_,_=w.Write(encoded)
 })
}
func(n *Node)postObservation(ctx context.Context,peer trust,path string,raw []byte,digest string,expires int64)(SignedObservation,error){
 if len(raw)==0||len(raw)>MaxMessage||path!=ExecutionPath&&path!=StatusPath{return SignedObservation{},bad}
 host,e:=origin(peer.peer.Endpoint);if e!=nil{return SignedObservation{},bad}
 req,e:=http.NewRequestWithContext(ctx,"POST",peer.peer.Endpoint+path,bytes.NewReader(raw));if e!=nil{return SignedObservation{},bad}
 req.GetBody=nil // no replayable request body
 req.Header.Set("Content-Type","application/json")
 client:=outbound.Client(10*time.Second,host);if n.client!=nil{client=n.client(host)}
 resp,e:=client.Do(req);if e!=nil{return SignedObservation{},bad};defer resp.Body.Close()
 if resp.StatusCode!=200||!strings.EqualFold(resp.Header.Get("Content-Type"),"application/json"){return SignedObservation{},bad}
 b,e:=outbound.ReadBounded(resp.Body,MaxMessage);if e!=nil{return SignedObservation{},bad}
 reply,e:=decodeCanonical[SignedObservation](b);if e!=nil{return SignedObservation{},bad}
 if _,e=n.verifyObservation(peer.peer.ID,raw,digest,expires,reply,time.Now());e!=nil{return SignedObservation{},bad}
 return reply,nil
}
// Deliver performs exactly one guarded POST, after caller has persisted its
// local admission. A response is only a signed remote observation.
func(n *Node)Deliver(ctx context.Context,to string,proof SignedDelegation,input json.RawMessage)error{
 peer,e:=n.sourceProof(proof,time.Now(),true);if e!=nil||to!=proof.Payload.To{return bad}
 _,digest,e:=delegationInput(input);if e!=nil||digest!=proof.Payload.InputDigest{return bad}
 raw,e:=json.Marshal(ExecutionMessage{proof,input});if e!=nil{return bad}
 _,e=n.postObservation(ctx,peer,ExecutionPath,raw,proofDigest(proof),proof.Payload.Expires);return e
}
// QueryStatus never sends the input, invokes execution or replays the intent.
func(n *Node)QueryStatus(ctx context.Context,proof SignedDelegation)(SignedObservation,error){
 peer,e:=n.sourceProof(proof,time.Now(),false);if e!=nil{return SignedObservation{},bad}
 query,e:=n.statusQuery(proof,time.Now());if e!=nil{return SignedObservation{},bad}
 raw,e:=json.Marshal(query);if e!=nil{return SignedObservation{},bad}
 return n.postObservation(ctx,peer,StatusPath,raw,proofDigest(proof),query.Payload.Challenge.Expires)
}
