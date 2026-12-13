// Package federation implements the F21 discovery trust boundary. Discovery
// is advisory metadata, never an execution credential or an approval.
package federation

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "sort"
 "strings"
 "sync"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/outbound"
 "github.com/vaibhav/pul/internal/signedevidence"
 "github.com/vaibhav/pul/internal/secret"
)
const DiscoveryPath="/v1/federation/discover"
const MaxMessage=64<<10
const MaxPeers=32
const MaxCapabilities=128
const maxReplay=4096
const ttl=30
const skew=5
const requestDomain="pul-federation-discovery-request-v1"
const responseDomain="pul-federation-discovery-response-v1"
var bad=errors.New("federation trust or message unavailable")
var digestPattern=regexp.MustCompile("^sha256:[a-f0-9]{64}$")
var noncePattern=regexp.MustCompile("^[a-f0-9]{64}$")
var operationPattern=regexp.MustCompile("^[a-z][a-z0-9_.-]{0,100}$")
var versionPattern=regexp.MustCompile("^[A-Za-z0-9_.-]{1,64}$")
type Peer struct{
 ID string `json:"id"`
 PublicKey string `json:"publicKey"`
 Endpoint string `json:"endpoint"`
 Expires int64 `json:"expires"`
 Exports []string `json:"exports"`
}
type Capability struct{
 Name string `json:"name"`
 Version string `json:"version"`
 Contract string `json:"contract"`
 Risk model.RiskLevel `json:"risk"`
 Approval model.ApprovalMode `json:"approval"`
}
type Challenge struct{
 Version int `json:"version"`
 From string `json:"from"`
 To string `json:"to"`
 Nonce string `json:"nonce"`
 Issued int64 `json:"issued"`
 Expires int64 `json:"expires"`
}
type Request struct{
 Payload Challenge `json:"payload"`
 Signature string `json:"signature"`
}
type Discovery struct{
 Version int `json:"version"`
 From string `json:"from"`
 To string `json:"to"`
 RequestDigest string `json:"requestDigest"`
 Expires int64 `json:"expires"`
 Capabilities []Capability `json:"capabilities"`
}
type Reply struct{
 Payload Discovery `json:"payload"`
 Signature string `json:"signature"`
}
type trust struct{
 peer Peer
 public ed25519.PublicKey
 capabilities []Capability
}
type Node struct{
 id string
 key ed25519.PrivateKey
 mu sync.Mutex
 peers map[string]trust
 seen map[string]int64
 slots chan struct{}
 window int64
 requests int
 revocations secret.Store
 pendingRevocations map[string]bool
 routes map[DelegationRoute]struct{}
 outboundRoutes map[string]OutboundRoute
 client func(string)*http.Client // package-private controlled-test transport
}
func Identity(pub ed25519.PublicKey)string{return signedevidence.KeyID(pub)}
func ValidID(id string)bool{return digestPattern.MatchString(id)}
func ValidAuthority(authority string)bool{_,e:=origin("https://"+authority);return e==nil}
func validRisk(r model.RiskLevel)bool{
 switch r{case model.RiskRead,model.RiskWrite,model.RiskExternalWrite,model.RiskDestructive,model.RiskAdmin:return true};return false
}
func validCapability(c Capability)bool{
 return operationPattern.MatchString(c.Name)&&versionPattern.MatchString(c.Version)&&digestPattern.MatchString(c.Contract)&&validRisk(c.Risk)&&(c.Approval==model.ApprovalNone||c.Approval==model.ApprovalRequired||c.Approval==model.ApprovalAlways)
}
func origin(raw string)(string,error){
 host,e:=outbound.Host(raw);if e!=nil{return "",bad}
 u,e:=url.Parse(raw);if e!=nil||u.Path!=""||u.RawPath!=""||u.RawQuery!=""||u.ForceQuery||u.Host!=host{return "",bad}
 return host,nil
}
func New(key ed25519.PrivateKey,peers []Peer,ops []model.Operation)(*Node,error){
 if len(key)!=ed25519.PrivateKeySize||!bytes.Equal(ed25519.NewKeyFromSeed(key.Seed()),key)||len(peers)>MaxPeers{return nil,bad}
 n:=&Node{id:Identity(key.Public().(ed25519.PublicKey)),key:append(ed25519.PrivateKey(nil),key...),peers:map[string]trust{},seen:map[string]int64{},slots:make(chan struct{},16)}
 byName:=map[string]Capability{}
 for _,op:=range ops{
  if op.ExecutionMode!="native"{continue}
  c:=Capability{op.Name,op.Version,model.Digest(op),op.Risk,op.ApprovalDefault}
  if !validCapability(c){continue}
  if _,exists:=byName[c.Name];exists{return nil,bad};byName[c.Name]=c
 }
 endpoints:=map[string]bool{}
 for _,p:=range peers{
  pub,e:=base64.RawStdEncoding.Strict().DecodeString(p.PublicKey)
  if e!=nil||len(pub)!=ed25519.PublicKeySize||base64.RawStdEncoding.EncodeToString(pub)!=p.PublicKey||p.ID!=Identity(pub)||p.ID==n.id||p.Expires<=0||len(p.Exports)>MaxCapabilities{return nil,bad}
  if _,e=origin(p.Endpoint);e!=nil{return nil,bad}
  if _,exists:=n.peers[p.ID];exists||endpoints[p.Endpoint]{return nil,bad};endpoints[p.Endpoint]=true
  t:=trust{peer:p,public:append(ed25519.PublicKey(nil),pub...),capabilities:[]Capability{}}
  t.peer.Exports=append([]string(nil),p.Exports...)
  seen:=map[string]bool{}
  for _,name:=range p.Exports{
   c,ok:=byName[name];if !ok||seen[name]{return nil,bad};seen[name]=true;t.capabilities=append(t.capabilities,c)
  }
  sort.Slice(t.capabilities,func(i,j int)bool{return t.capabilities[i].Name<t.capabilities[j].Name})
  n.peers[p.ID]=t
 }
 return n,nil
}
func(n *Node)ID()string{return n.id}
// Revoke linearizes with discovery admission. Production persists a vault tombstone.
func(n *Node)Revoke(id string)bool{return n.RevokePeer(id)==nil}
var ErrRevocationPersistence=errors.New("peer blocked in memory; revocation persistence failed")
const maxTombstones=4096
func(n *Node)revocationPrefix()string{return "federation/revoked/"+n.id+"/"}
func(n *Node)UseRevocations(vault secret.Store)error{
 n.mu.Lock();defer n.mu.Unlock()
 if vault==nil||n.revocations!=nil{return bad}
 keys,e:=vault.List(n.revocationPrefix());if e!=nil||len(keys)>maxTombstones{return bad}
 revoked:=[]string{}
 for id:=range n.peers{
  v,ok,e:=vault.Get(n.revocationPrefix()+id);if e!=nil||ok&&string(v)!="revoked-v1"{return bad}
  if ok{revoked=append(revoked,id)}
 }
 for _,id:=range revoked{delete(n.peers,id)}
 n.revocations=vault;n.pendingRevocations=map[string]bool{};return nil
}
func(n *Node)RevokePeer(id string)error{
 n.mu.Lock();defer n.mu.Unlock()
 if _,ok:=n.peers[id];!ok&&!n.pendingRevocations[id]{return bad}
 delete(n.peers,id)
 if n.revocations==nil{return nil}
 n.pendingRevocations[id]=true
 keys,e:=n.revocations.List(n.revocationPrefix());if e!=nil||len(keys)>=maxTombstones{return ErrRevocationPersistence}
 if e=n.revocations.Put(n.revocationPrefix()+id,[]byte("revoked-v1"));e!=nil{return ErrRevocationPersistence}
 delete(n.pendingRevocations,id);return nil
}
func(n *Node)trusted(id string,now int64)(trust,bool){
 p,ok:=n.peers[id];return p,ok&&now<p.peer.Expires
}
func canonical(v any,domain string)([]byte,error){
 raw,e:=json.Marshal(v);if e!=nil||len(raw)>MaxMessage{return nil,bad};return append([]byte(domain+"\x00"),raw...),nil
}
func sign(key ed25519.PrivateKey,v any,domain string)(string,error){
 b,e:=canonical(v,domain);if e!=nil{return "",e};return base64.RawStdEncoding.EncodeToString(ed25519.Sign(key,b)),nil
}
func verify(pub ed25519.PublicKey,v any,domain,sig string)bool{
 b,e:=canonical(v,domain);if e!=nil{return false}
 raw,e:=base64.RawStdEncoding.Strict().DecodeString(sig)
 return e==nil&&len(raw)==ed25519.SignatureSize&&base64.RawStdEncoding.EncodeToString(raw)==sig&&ed25519.Verify(pub,b,raw)
}
func validChallenge(c Challenge,now int64)bool{
 return c.Version==1&&digestPattern.MatchString(c.From)&&digestPattern.MatchString(c.To)&&c.From!=c.To&&noncePattern.MatchString(c.Nonce)&&c.Issued>=now-ttl&&c.Issued<=now+skew&&c.Expires==c.Issued+ttl&&now<c.Expires
}
func(n *Node)challenge(id string,now time.Time)(Request,error){
 n.mu.Lock();defer n.mu.Unlock()
 if _,ok:=n.trusted(id,now.Unix());!ok{return Request{},bad}
 var nonce [32]byte;if _,e:=rand.Read(nonce[:]);e!=nil{return Request{},bad}
 p:=Challenge{1,n.id,id,hex.EncodeToString(nonce[:]),now.Unix(),now.Unix()+ttl}
 sig,e:=sign(n.key,p,requestDomain);return Request{p,sig},e
}
func(n *Node)respond(req Request,now time.Time)(Reply,error){
 n.mu.Lock();defer n.mu.Unlock()
 ts:=now.Unix();p:=req.Payload;t,ok:=n.trusted(p.From,ts)
 if !ok||p.To!=n.id||!validChallenge(p,ts)||!verify(t.public,p,requestDomain,req.Signature){return Reply{},bad}
 for k,expires:=range n.seen{if expires<=ts{delete(n.seen,k)}}
 replay:=p.From+":"+p.Nonce;if _,ok:=n.seen[replay];ok||len(n.seen)>=maxReplay{return Reply{},bad}
 raw,e:=json.Marshal(req);if e!=nil{return Reply{},bad}
 expires:=min(p.Expires,t.peer.Expires)
 caps:=append([]Capability{},t.capabilities...)
 out:=Discovery{1,n.id,p.From,signedevidence.Digest(raw),expires,caps}
 sig,e:=sign(n.key,out,responseDomain);if e!=nil{return Reply{},e}
 n.seen[replay]=p.Expires
 return Reply{out,sig},nil
}
func(n *Node)verifyReply(req Request,reply Reply,now time.Time)([]Capability,error){
 n.mu.Lock();defer n.mu.Unlock()
 ts:=now.Unix();p:=req.Payload;t,ok:=n.trusted(p.To,ts);r:=reply.Payload
 if !ok||p.From!=n.id||!validChallenge(p,ts)||!verify(n.key.Public().(ed25519.PublicKey),p,requestDomain,req.Signature)||r.Version!=1||r.From!=p.To||r.To!=n.id||r.Expires>p.Expires||r.Expires<=ts||len(r.Capabilities)>MaxCapabilities||r.Capabilities==nil{return nil,bad}
 raw,e:=json.Marshal(req);if e!=nil||r.RequestDigest!=signedevidence.Digest(raw)||!verify(t.public,r,responseDomain,reply.Signature){return nil,bad}
 for i,c:=range r.Capabilities{if !validCapability(c)||i>0&&r.Capabilities[i-1].Name>=c.Name{return nil,bad}}
 return append([]Capability{},r.Capabilities...),nil
}
func decodeCanonical[T any](raw []byte)(T,error){
 var out T
 if len(raw)==0||len(raw)>MaxMessage{return out,bad}
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if d.Decode(&out)!=nil||d.Decode(new(any))!=io.EOF{return out,bad}
 var compact bytes.Buffer;b,e:=json.Marshal(out)
 if e!=nil||json.Compact(&compact,raw)!=nil||!bytes.Equal(compact.Bytes(),b){return out,bad}
 return out,nil
}
// ParsePeers requires a canonical ordered JSON array of Peer records, allowing
// insignificant whitespace but rejecting duplicate and case-aliased fields.
func ParsePeers(raw []byte)([]Peer,error){
 peers,e:=decodeCanonical[[]Peer](raw);if e!=nil||peers==nil||len(peers)>MaxPeers{return nil,bad};return peers,nil
}
func(n *Node)admit(now time.Time)bool{
 n.mu.Lock();defer n.mu.Unlock()
 if n.window!=now.Unix(){n.window=now.Unix();n.requests=0}
 if n.requests>=64{return false};n.requests++;return true
}
// Handler exposes only signed metadata; caller must terminate TLS directly.
func(n *Node)Handler(authority string)http.Handler{
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Cache-Control","no-store")
  if r.URL.Path!=DiscoveryPath||r.URL.RawPath!=""||r.URL.RawQuery!=""||r.Method!="POST"{w.WriteHeader(404);return}
  if r.TLS==nil||r.TLS.Version<0x0303||r.Host!=authority||r.Header.Get("Origin")!=""||r.Header.Get("Authorization")!=""||r.Header.Get("Cookie")!=""||r.Header.Get("Content-Type")!="application/json"||r.Header.Get("Content-Encoding")!=""{w.WriteHeader(400);return}
  if !n.admit(time.Now()){w.WriteHeader(429);return}
  select{case n.slots<-struct{}{}:defer func(){<-n.slots}();default:w.WriteHeader(429);return}
  raw,e:=io.ReadAll(http.MaxBytesReader(w,r.Body,MaxMessage));if e!=nil{w.WriteHeader(413);return}
  req,e:=decodeCanonical[Request](raw);if e!=nil{w.WriteHeader(400);return}
  reply,e:=n.respond(req,time.Now());if e!=nil{w.WriteHeader(403);return}
  encoded,e:=json.Marshal(reply);if e!=nil||len(encoded)>MaxMessage{w.WriteHeader(503);return}
  w.Header().Set("Content-Type","application/json");_,_=w.Write(encoded)
 })
}
// Discover verifies an uncached, challenge-bound response. Successful contact
// means only this discovery endpoint was reachable and authenticated, not that
// a connector or external provider is healthy or an operation is authorized.
func(n *Node)Discover(ctx context.Context,id string)([]Capability,error){
 req,e:=n.challenge(id,time.Now());if e!=nil{return nil,bad}
 n.mu.Lock();t,ok:=n.trusted(id,time.Now().Unix());n.mu.Unlock();if !ok{return nil,bad}
 host,e:=origin(t.peer.Endpoint);if e!=nil{return nil,bad}
 raw,e:=json.Marshal(req);if e!=nil{return nil,bad}
 call,e:=http.NewRequestWithContext(ctx,"POST",t.peer.Endpoint+DiscoveryPath,bytes.NewReader(raw));if e!=nil{return nil,bad}
 call.Header.Set("Content-Type","application/json")
 client:=outbound.Client(10*time.Second,host);if n.client!=nil{client=n.client(host)}
 resp,e:=client.Do(call);if e!=nil{return nil,bad};defer resp.Body.Close()
 if resp.StatusCode!=200||!strings.EqualFold(resp.Header.Get("Content-Type"),"application/json"){return nil,bad}
 b,e:=outbound.ReadBounded(resp.Body,MaxMessage);if e!=nil{return nil,bad}
 reply,e:=decodeCanonical[Reply](b);if e!=nil{return nil,bad}
 return n.verifyReply(req,reply,time.Now())
}
