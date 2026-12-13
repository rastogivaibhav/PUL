package federation

import (
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
)

func TestF21TLSExecutionAndStatusProtocol(t *testing.T){
 t.Setenv("PUL_SECRET_KEY","")
 a,b:=fixtureKey(t),fixtureKey(t);now:=time.Now()
 ops:=fixtureOperations();ops[0].Provider="fixture"
 pa:=fixturePeer(a,"https://a.example.com",now.Add(time.Hour),ops[0].Name)
 pb:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 left,e:=New(a,[]Peer{pb},ops);if e!=nil{t.Fatal(e)}
 right,e:=New(b,[]Peer{pa},ops);if e!=nil{t.Fatal(e)}
 route:=DelegationRoute{Peer:pa.ID,SourceApp:"source",DestinationApp:"f21-peer-receiver",Operation:ops[0].Name,Contract:model.Digest(ops[0]),Connection:"fixture:work",Environment:"local"}
 out:=OutboundRoute{To:pb.ID,Route:route,LocalConnection:"fixture:f21-route-peer",LocalEnvironment:"local"}
 va,e:=secret.NewEncryptedFileStore(filepath.Join(t.TempDir(),"source.json"));if e!=nil{t.Fatal(e)}
 vb,e:=secret.NewEncryptedFileStore(filepath.Join(t.TempDir(),"receiver.json"));if e!=nil{t.Fatal(e)}
 if e=left.InstallOutboundRoutes(va,[]OutboundRoute{out},ops,now);e!=nil{t.Fatal(e)}
 if e=right.InstallRoutes(vb,[]DelegationRoute{route},now);e!=nil{t.Fatal(e)}
 raw:=json.RawMessage(`{"value":"example"}`)
 claims:=SourceAuthorization{PolicyDigest:model.Digest("policy"),ApprovalDigest:model.Digest("approval"),ReceiptDigest:model.Digest("receipt")}
 proof,e:=left.SignAuthorizedDelegation(pb.ID,route,strings.Repeat("a",64),raw,claims,now);if e!=nil{t.Fatal(e)}
 encoded,_:=json.Marshal(proof);digest:=model.Digest(json.RawMessage(encoded))
 var deliveries atomic.Int32
 handler:=right.HandlerWithExecution("b.example.com",func(ctx context.Context,p SignedDelegation,input json.RawMessage){
  if p.Payload.Intent!=proof.Payload.Intent||!bytes.Equal(input,raw){t.Error("wrong delivery")}
  deliveries.Add(1)
 },func(q StatusLookup)Observation{
  if q.Route!=route||q.DelegationDigest!=digest||!strings.HasPrefix(q.IdempotencyKey,"f21-"){return Observation{Status:"unavailable",Effect:"unknown"}}
  return Observation{Status:"approval_required",Effect:"not_attempted",ReceiptID:"rec_1",EvidenceDigest:model.Digest("fixture-attestation")}
 })
 srv:=httptest.NewTLSServer(handler);defer srv.Close()
 left.client=func(string)*http.Client{
  c:=*srv.Client();base:=c.Transport;c.Transport=roundTripFunc(func(r *http.Request)(*http.Response,error){clone:=r.Clone(r.Context());u:=*r.URL;u.Host=srv.Listener.Addr().String();clone.URL=&u;clone.Host="b.example.com";return base.RoundTrip(clone)});c.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse};return &c
 }
 if e=left.Deliver(context.Background(),pb.ID,proof,raw);e!=nil||deliveries.Load()!=1{t.Fatal("TLS delivery failed",e)}
 observed,e:=left.QueryStatus(context.Background(),proof);if e!=nil||observed.Payload.Observation.Status!="approval_required"||observed.Payload.DelegationDigest!=digest||deliveries.Load()!=1{t.Fatal("read-only status reconciliation failed",e)}
 query,e:=left.statusQuery(proof,time.Now());if e!=nil{t.Fatal(e)}
 body,_:=json.Marshal(query)
 req:=func(body []byte,header bool)*httptest.ResponseRecorder{
  r:=httptest.NewRequest("POST","https://b.example.com"+StatusPath,bytes.NewReader(body));r.Header.Set("Content-Type","application/json");if header{r.Header.Set("Authorization","Bearer fixture-forbidden")}
  w:=httptest.NewRecorder();handler.ServeHTTP(w,r);return w
 }
 if w:=req(body,true);w.Code==200{t.Fatal("ambient credentials accepted")}
 bad:=query;bad.Payload.DelegationDigest=model.Digest("other");altered,_:=json.Marshal(bad)
 if w:=req(altered,false);w.Code==200{t.Fatal("tampered status query accepted")}
 w:=req(body,false);if w.Code!=200{t.Fatal("signed query rejected",w.Code)}
 reply,e:=decodeCanonical[SignedObservation](w.Body.Bytes());if e!=nil{t.Fatal(e)}
 if _,e=left.verifyObservation(pb.ID,body,digest,query.Payload.Challenge.Expires,reply,time.Now());e!=nil{t.Fatal("bound reply rejected")}
 if w=req(body,false);w.Code==200{t.Fatal("replayed status challenge accepted")}
 reply.Payload.Observation.Status="completed"
 if _,e=left.verifyObservation(pb.ID,body,digest,query.Payload.Challenge.Expires,reply,time.Now());e==nil{t.Fatal("tampered reply accepted")}
 if deliveries.Load()!=1{t.Fatal("status triggered delivery")}
 if !right.Revoke(pa.ID){t.Fatal("revoke failed")}
 if _,e=left.QueryStatus(context.Background(),proof);e==nil{t.Fatal("revoked peer queried status")}
 if deliveries.Load()!=1{t.Fatal("revocation or status retransmitted intent")}
}
