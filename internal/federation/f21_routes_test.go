package federation

import(
 "context"
 "encoding/json"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
 "github.com/vaibhav/pul/internal/sqlstore"
)

func TestF21DurableRoutePinsAndIntentReservation(t *testing.T){
 t.Setenv("PUL_SECRET_KEY","")
 now:=time.Now().UTC();a,b,c:=fixtureKey(t),fixtureKey(t),fixtureKey(t)
 pa:=fixturePeer(a,"https://a.example.com",now.Add(time.Hour),"api.fixture.read")
 pb:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 pc:=fixturePeer(c,"https://c.example.com",now.Add(time.Hour),"api.fixture.read")
 left,e:=New(a,[]Peer{pb},fixtureOperations());if e!=nil{t.Fatal(e)}
 dir:=t.TempDir();vp:=filepath.Join(dir,"vault.json")
 vault,e:=secret.NewEncryptedFileStore(vp);if e!=nil{t.Fatal(e)}
 route:=DelegationRoute{Peer:pa.ID,SourceApp:"source",DestinationApp:"receiver",Operation:"api.fixture.read",Contract:model.Digest(fixtureOperations()[0]),Connection:"fixture:work",Environment:"local"}
 makeNode:=func()*Node{n,e:=New(b,[]Peer{pa,pc},fixtureOperations());if e!=nil{t.Fatal(e)};return n}
 right:=makeNode();raw:=json.RawMessage(`{"value":"example"}`)
 intent:=strings.Repeat("a",64)
 signed,e:=left.SignDelegation(pb.ID,route,intent,raw,now);if e!=nil{t.Fatal(e)}
 if _,e=right.PrepareInstalledDelegation(signed,raw,fixtureOperations()[0],now);e==nil{t.Fatal("uninstalled route admitted")}
 if e=right.InstallRoutes(vault,[]DelegationRoute{route},now);e!=nil{t.Fatal(e)}
 if e=right.InstallRoutes(vault,[]DelegationRoute{route},now);e==nil{t.Fatal("hot route installation admitted")}
 req,e:=right.PrepareInstalledDelegation(signed,raw,fixtureOperations()[0],now);if e!=nil{t.Fatal(e)}
 ctx:=context.Background();dbpath:=filepath.Join(dir,"state.sqlite")
 db,e:=sqlstore.Open(ctx,"sqlite",dbpath);if e!=nil{t.Fatal(e)}
 if _,exists,e:=db.ReserveIdempotency(req.Caller.App,req.IdempotencyKey,"rec_1",req.Operation,model.RequestFingerprint(req));e!=nil||exists{t.Fatal("initial reservation failed",e)}
 if e=db.Close();e!=nil{t.Fatal(e)}
 reopened,e:=secret.NewEncryptedFileStore(vp);if e!=nil{t.Fatal(e)}
 right=makeNode();if e=right.InstallRoutes(reopened,[]DelegationRoute{route},now);e!=nil{t.Fatal("unchanged routes failed restart",e)}
 renewed,e:=left.SignDelegation(pb.ID,route,intent,raw,now.Add(time.Second));if e!=nil{t.Fatal(e)}
 req,e=right.PrepareInstalledDelegation(renewed,raw,fixtureOperations()[0],now.Add(time.Second));if e!=nil{t.Fatal(e)}
 db,e=sqlstore.Open(ctx,"sqlite",dbpath);if e!=nil{t.Fatal(e)};defer db.Close()
 existing,exists,e:=db.ReserveIdempotency(req.Caller.App,req.IdempotencyKey,"rec_2",req.Operation,model.RequestFingerprint(req));if e!=nil||!exists||existing.ID!="rec_1"{t.Fatal("durable intent reservation lost",e)}
 // An absent configuration disables admission but retains the historical pin.
 removed:=makeNode();if e=removed.InstallRoutes(reopened,nil,now);e!=nil{t.Fatal(e)}
 if _,e=removed.PrepareInstalledDelegation(signed,raw,fixtureOperations()[0],now);e==nil{t.Fatal("removed route active")}
 for _,mutate:=range []func(*DelegationRoute){
  func(r *DelegationRoute){r.DestinationApp="different"},
  func(r *DelegationRoute){r.Connection="fixture:other"},
  func(r *DelegationRoute){r.Peer=pc.ID},
  func(r *DelegationRoute){r.SourceApp="another"},
 }{badRoute:=route;mutate(&badRoute);if e=makeNode().InstallRoutes(reopened,[]DelegationRoute{badRoute},now);e==nil{t.Fatal("persistent route pin or app ownership bypassed")}}
}
func TestF21StrictDelegationEnvelope(t *testing.T){
 now:=time.Now();a,b:=fixtureKey(t),fixtureKey(t);pb:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 n,e:=New(a,[]Peer{pb},fixtureOperations());if e!=nil{t.Fatal(e)}
 route:=DelegationRoute{Peer:n.ID(),SourceApp:"source",DestinationApp:"receiver",Operation:"api.fixture.read",Contract:model.Digest(fixtureOperations()[0]),Connection:"fixture:work",Environment:"local"}
 signed,e:=n.SignDelegation(pb.ID,route,strings.Repeat("a",64),json.RawMessage(`{}`),now);if e!=nil{t.Fatal(e)}
 raw,_:=json.Marshal(signed)
 if parsed,e:=ParseSignedDelegation(raw);e!=nil||parsed!=signed{t.Fatal("canonical envelope rejected",e)}
 for _,bad:=range []string{
  strings.Replace(string(raw),`"version":1`,`"version":1,"version":1`,1),
  strings.Replace(string(raw),`"signature":`,`"Signature":`,1),
  strings.Replace(string(raw),`"signature":`,`"unknown":true,"signature":`,1),
  string(raw)+"{}",
 }{if _,e:=ParseSignedDelegation([]byte(bad));e==nil{t.Fatal("ambiguous envelope accepted")}}
}
