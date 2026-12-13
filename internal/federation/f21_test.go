package federation

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/base64"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "sync"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

func fixtureKey(t *testing.T) ed25519.PrivateKey {
 t.Helper()
 _,k,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)};return k
}
func fixturePeer(k ed25519.PrivateKey,endpoint string,expires time.Time,exports ...string) Peer {
 return Peer{ID:Identity(k.Public().(ed25519.PublicKey)),PublicKey:base64.RawStdEncoding.EncodeToString(k.Public().(ed25519.PublicKey)),Endpoint:endpoint,Expires:expires.Unix(),Exports:exports}
}
func fixtureOperations() []model.Operation {
 return []model.Operation{
  {Name:"api.fixture.read",Version:"legacy-v1",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone,ExecutionMode:"native"},
  {Name:"api.fixture.write",Version:"legacy-v1",Risk:model.RiskWrite,ApprovalDefault:model.ApprovalRequired,ExecutionMode:"native"},
  {Name:"api.fixture.catalogue",Version:"legacy-v1",ExecutionMode:"catalog_only"},
 }
}
func TestF21IndependentTrustAndScopedDiscovery(t *testing.T){
 a,b:=fixtureKey(t),fixtureKey(t);now:=time.Now().UTC()
 pa:=fixturePeer(a,"https://a.example.com",now.Add(time.Hour),"api.fixture.read")
 pb:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 left,e:=New(a,[]Peer{pb},fixtureOperations());if e!=nil{t.Fatal(e)}
 right,e:=New(b,[]Peer{pa},fixtureOperations());if e!=nil{t.Fatal(e)}
 if left.ID()==right.ID(){t.Fatal("shared runtime identity")}
 req,e:=left.challenge(pb.ID,now);if e!=nil{t.Fatal(e)}
 reply,e:=right.respond(req,now);if e!=nil{t.Fatal(e)}
 caps,e:=left.verifyReply(req,reply,now);if e!=nil||len(caps)!=1||caps[0].Name!="api.fixture.read"||caps[0].Contract!=model.Digest(fixtureOperations()[0]){t.Fatal("scoped capability discovery failed",e)}
 if _,e=right.respond(req,now);e==nil{t.Fatal("replayed challenge accepted")}
 wrong:=reply;wrong.Payload.Capabilities[0].Contract=model.Digest("substituted")
 if _,e=left.verifyReply(req,wrong,now);e==nil{t.Fatal("tampered contract accepted")}
 fresh,e:=left.challenge(pb.ID,now);if e!=nil{t.Fatal(e)}
 if _,e=left.verifyReply(fresh,reply,now);e==nil{t.Fatal("response substitution accepted")}
 if !right.Revoke(pa.ID){t.Fatal("revocation failed")}
 if _,e=right.respond(fresh,now);e==nil{t.Fatal("revoked peer admitted")}
 if !left.Revoke(pb.ID){t.Fatal("outgoing revocation failed")}
 if _,e=left.verifyReply(req,reply,now);e==nil{t.Fatal("revoked reply accepted")}
}
func TestF21FailClosedPeerConfiguration(t *testing.T){
 a,b:=fixtureKey(t),fixtureKey(t);now:=time.Now().UTC()
 p:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 for _,endpoint:=range []string{"http://b.example.com","https://127.0.0.1","https://b.example.com/path","https://b.example.com?x=1","https://b.example.com:8443","https://b.example.com#x","https://user@b.example.com"}{
  q:=p;q.Endpoint=endpoint;if _,e:=New(a,[]Peer{q},fixtureOperations());e==nil{t.Fatal("unsafe peer origin")}
 }
 q:=p;q.ID=Identity(a.Public().(ed25519.PublicKey));if _,e:=New(a,[]Peer{q},fixtureOperations());e==nil{t.Fatal("identity mismatch accepted")}
 if _,e:=New(a,[]Peer{p,p},fixtureOperations());e==nil{t.Fatal("duplicate peer accepted")}
 q=p;q.Exports=[]string{"api.fixture.catalogue"};if _,e:=New(a,[]Peer{q},fixtureOperations());e==nil{t.Fatal("catalogue exported as executable capability")}
 q=p;q.Expires=now.Add(-time.Second).Unix();n,e:=New(a,[]Peer{q},fixtureOperations());if e!=nil{t.Fatal(e)}
 if _,e=n.challenge(q.ID,now);e==nil{t.Fatal("expired trust admitted")}
}
func TestF21TLSDiscoveryAndNoExecutionSurface(t *testing.T){
 a,b:=fixtureKey(t),fixtureKey(t);now:=time.Now()
 pa:=fixturePeer(a,"https://a.example.com",now.Add(time.Hour),"api.fixture.read")
 pb:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 left,e:=New(a,[]Peer{pb},fixtureOperations());if e!=nil{t.Fatal(e)}
 right,e:=New(b,[]Peer{pa},fixtureOperations());if e!=nil{t.Fatal(e)}
 srv:=httptest.NewTLSServer(right.Handler("b.example.com"));defer srv.Close()
 left.client=func(string)*http.Client{
  c:=*srv.Client();base:=c.Transport;c.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){clone:=r.Clone(r.Context());u:=*r.URL;u.Host=srv.Listener.Addr().String();clone.URL=&u;clone.Host="b.example.com";return base.RoundTrip(clone)});return &c
 }
 caps,e:=left.Discover(context.Background(),pb.ID);if e!=nil||len(caps)!=1{t.Fatal("TLS discovery failed",e)}
 for _,path:=range []string{"/v1/execute","/v1/apps","/v1/connections","/health"}{
  r:=httptest.NewRequest("POST","https://b.example.com"+path,bytes.NewReader(nil));w:=httptest.NewRecorder();right.Handler("b.example.com").ServeHTTP(w,r);if w.Code!=404{t.Fatal("unexpected federation surface")}
 }
 req,e:=left.challenge(pb.ID,time.Now());if e!=nil{t.Fatal(e)}
 raw,_:=json.Marshal(req)
 for _,body:=range [][]byte{append(append([]byte(nil),raw...),[]byte("{}")...),bytes.Replace(raw,[]byte(`"signature":`),[]byte(`"signature":"duplicate","signature":`),1)}{
  r:=httptest.NewRequest("POST","https://b.example.com"+DiscoveryPath,bytes.NewReader(body));r.Header.Set("Content-Type","application/json");w:=httptest.NewRecorder();right.Handler("b.example.com").ServeHTTP(w,r);if w.Code==200{t.Fatal("ambiguous message accepted")}
 }
 r:=httptest.NewRequest("POST","http://b.example.com"+DiscoveryPath,bytes.NewReader(raw));r.Header.Set("Content-Type","application/json");w:=httptest.NewRecorder();right.Handler("b.example.com").ServeHTTP(w,r);if w.Code==200{t.Fatal("plaintext transport accepted")}
}
type roundTripFunc func(*http.Request)(*http.Response,error)
func(f roundTripFunc)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestF21ConcurrentReplayOnlyOneAdmission(t *testing.T){
 a,b:=fixtureKey(t),fixtureKey(t);now:=time.Now()
 pa:=fixturePeer(a,"https://a.example.com",now.Add(time.Hour))
 pb:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 left,_:=New(a,[]Peer{pb},nil);right,_:=New(b,[]Peer{pa},nil)
 req,e:=left.challenge(pb.ID,now);if e!=nil{t.Fatal(e)}
 var wg sync.WaitGroup;results:=make(chan bool,32)
 for i:=0;i<32;i++{wg.Add(1);go func(){defer wg.Done();_,e:=right.respond(req,now);results<-e==nil}()}
 wg.Wait();close(results);count:=0;for ok:=range results{if ok{count++}};if count!=1{t.Fatal("concurrent replay admitted")}
}

func TestF21RejectUntrustedExpiredAndWrongAudience(t *testing.T){
 a,b,c:=fixtureKey(t),fixtureKey(t),fixtureKey(t);now:=time.Now().UTC()
 pa:=fixturePeer(a,"https://a.example.com",now.Add(time.Hour))
 pb:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 pc:=fixturePeer(c,"https://c.example.com",now.Add(time.Hour))
 left,_:=New(a,[]Peer{pb,pc},nil);right,_:=New(b,[]Peer{pa},nil);rogue,_:=New(c,[]Peer{pb},nil)
 req,e:=rogue.challenge(pb.ID,now);if e!=nil{t.Fatal(e)}
 if _,e=right.respond(req,now);e==nil{t.Fatal("unknown peer admitted")}
 req,e=left.challenge(pc.ID,now);if e!=nil{t.Fatal(e)}
 if _,e=right.respond(req,now);e==nil{t.Fatal("wrong audience admitted")}
 req,e=left.challenge(pb.ID,now);if e!=nil{t.Fatal(e)}
 if _,e=right.respond(req,now.Add(31*time.Second));e==nil{t.Fatal("expired challenge admitted")}
 tampered:=req;tampered.Payload.Nonce="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
 if _,e=right.respond(tampered,now);e==nil{t.Fatal("tampered challenge admitted")}
 if _,e=right.respond(req,now);e!=nil{t.Fatal("invalid requests consumed valid challenge")}
}
