package federation

import (
 "encoding/json"
 "strings"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

func TestF21DelegationExactBinding(t *testing.T) {
 now:=time.Now().UTC()
 a,b:=fixtureKey(t),fixtureKey(t)
 pa:=fixturePeer(a,"https://a.example.com",now.Add(time.Hour),"api.fixture.read")
 pb:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 left,e:=New(a,[]Peer{pb},fixtureOperations());if e!=nil{t.Fatal(e)}
 right,e:=New(b,[]Peer{pa},fixtureOperations());if e!=nil{t.Fatal(e)}
 route:=DelegationRoute{Peer:pa.ID,SourceApp:"source",DestinationApp:"receiver",Operation:"api.fixture.read",Contract:model.Digest(fixtureOperations()[0]),Connection:"fixture:work",Environment:"local"}
 input:=json.RawMessage(`{"value":"example"}`)
 intent:=strings.Repeat("a",64)
 signed,e:=left.SignDelegation(pb.ID,route,intent,input,now);if e!=nil{t.Fatal(e)}
 req,e:=right.PrepareDelegation(signed,input,route,fixtureOperations()[0],now)
 if e!=nil||req.Caller.App!="receiver"||req.Connection!="fixture:work"||req.Environment!="local"||req.Mode!="live"||req.OperationVersion!="legacy-v1"||req.IdempotencyKey==""{t.Fatal("exact mapped request rejected",e)}
 // Fresh signatures for one intent retain the same local durable reservation key.
 renewed,e:=left.SignDelegation(pb.ID,route,intent,input,now.Add(time.Second));if e!=nil{t.Fatal(e)}
 again,e:=right.PrepareDelegation(renewed,input,route,fixtureOperations()[0],now.Add(time.Second));if e!=nil||req.IdempotencyKey!=again.IdempotencyKey{t.Fatal("renewed intent lost idempotency",e)}
 // Changed input under the same intent MUST keep the reservation key so the
 // existing store rejects a changed fingerprint rather than dispatching twice.
 changed:=json.RawMessage(`{"value":"different"}`)
 altered,e:=left.SignDelegation(pb.ID,route,intent,changed,now);if e!=nil{t.Fatal(e)}
 candidate,e:=right.PrepareDelegation(altered,changed,route,fixtureOperations()[0],now)
 if e!=nil||candidate.IdempotencyKey!=req.IdempotencyKey||model.RequestFingerprint(candidate)==model.RequestFingerprint(req){t.Fatal("idempotency conflict cannot be detected",e)}
 for _,badInput:=range []json.RawMessage{changed,[]byte(`{"value":"example","value":"example"}`),[]byte(`{"value":"example"}{}`)}{
  if _,e=right.PrepareDelegation(signed,badInput,route,fixtureOperations()[0],now);e==nil{t.Fatal("substituted or ambiguous input accepted")}
 }
 for _,mutate:=range []func(*DelegationRoute){
  func(r *DelegationRoute){r.SourceApp="other"},
  func(r *DelegationRoute){r.DestinationApp="other"},
  func(r *DelegationRoute){r.Connection="fixture:other"},
  func(r *DelegationRoute){r.Environment="prod"},
  func(r *DelegationRoute){r.Contract=model.Digest("different")},
 }{other:=route;mutate(&other);if _,e=right.PrepareDelegation(signed,input,other,fixtureOperations()[0],now);e==nil{t.Fatal("route substitution accepted")}}
 op:=fixtureOperations()[0];op.Description="changed";if _,e=right.PrepareDelegation(signed,input,route,op,now);e==nil{t.Fatal("contract drift accepted")}
 if _,e=right.PrepareDelegation(signed,input,route,fixtureOperations()[0],now.Add(31*time.Second));e==nil{t.Fatal("expired delegation accepted")}
 tampered:=signed;tampered.Payload.Intent=strings.Repeat("b",64)
 if _,e=right.PrepareDelegation(tampered,input,route,fixtureOperations()[0],now);e==nil{t.Fatal("signature substitution accepted")}
 if !right.Revoke(pa.ID){t.Fatal("revoke failed")}
 if _,e=right.PrepareDelegation(signed,input,route,fixtureOperations()[0],now);e==nil{t.Fatal("revoked delegation accepted")}
}

func TestF21DelegationDoesNotGrantDiscoveryExports(t *testing.T){
 now:=time.Now()
 a,b:=fixtureKey(t),fixtureKey(t)
 pa:=fixturePeer(a,"https://a.example.com",now.Add(time.Hour),"api.fixture.read")
 pb:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 left,e:=New(a,[]Peer{pb},fixtureOperations());if e!=nil{t.Fatal(e)}
 right,e:=New(b,[]Peer{pa},fixtureOperations());if e!=nil{t.Fatal(e)}
 route:=DelegationRoute{Peer:pa.ID,SourceApp:"source",DestinationApp:"receiver",Operation:"api.fixture.write",Contract:model.Digest(fixtureOperations()[1]),Connection:"fixture:work",Environment:"local"}
 input:=json.RawMessage(`{}`)
 signed,e:=left.SignDelegation(pb.ID,route,strings.Repeat("a",64),input,now);if e!=nil{t.Fatal(e)}
 if _,e=right.PrepareDelegation(signed,input,route,fixtureOperations()[1],now);e==nil{t.Fatal("unexported operation admitted")}
 route.Operation="api.fixture.read";route.Contract=model.Digest(fixtureOperations()[0]);route.Connection=""
 if _,e=left.SignDelegation(pb.ID,route,strings.Repeat("a",64),input,now);e==nil{t.Fatal("missing destination credential binding accepted")}
}
