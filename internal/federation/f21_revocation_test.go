package federation

import(
 "path/filepath"
 "testing"
 "time"
 "github.com/vaibhav/pul/internal/secret"
)
func TestF21DurableRevocationSurvivesRestart(t *testing.T){
 t.Setenv("PUL_SECRET_KEY","")
 a,b:=fixtureKey(t),fixtureKey(t);now:=time.Now()
 p:=fixturePeer(b,"https://b.example.com",now.Add(time.Hour))
 path:=filepath.Join(t.TempDir(),"vault.json")
 vault,e:=secret.NewEncryptedFileStore(path);if e!=nil{t.Fatal(e)}
 n,e:=New(a,[]Peer{p},nil);if e!=nil{t.Fatal(e)}
 if e=n.UseRevocations(vault);e!=nil{t.Fatal(e)}
 if e=n.RevokePeer(p.ID);e!=nil{t.Fatal(e)}
 reopened,e:=secret.NewEncryptedFileStore(path);if e!=nil{t.Fatal(e)}
 next,e:=New(a,[]Peer{p},nil);if e!=nil{t.Fatal(e)}
 if e=next.UseRevocations(reopened);e!=nil{t.Fatal(e)}
 if _,e=next.challenge(p.ID,now);e==nil{t.Fatal("revocation lost across restart")}
}
