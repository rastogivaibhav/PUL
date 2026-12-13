package signedevidence

import(
 "crypto/ed25519"
 "crypto/rand"
 "encoding/json"
 "strings"
 "testing"
 "time"
)
func f19Record()Receipt{
 now:=time.Now().UTC().Truncate(time.Second)
 return Receipt{ID:"rec_123",Principal:"sha256:"+repeatHex("a"),Operation:"repo.github.search_code",Mode:"live",Status:"completed",ProviderEffect:"confirmed_success",RequestDigest:"sha256:"+repeatHex("b"),PolicyVersion:"sha256:"+repeatHex("c"),ConnectorVersion:"sha256:"+repeatHex("d"),PolicyDecision:"allow",ApprovalStatus:"none",CreatedAt:now,UpdatedAt:now}
}
func repeatHex(v string)string{out:="";for i:=0;i<64;i++{out+=v};return out}
func TestF19SignedReceiptAndManifest(t *testing.T){
 pub,key,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 s,err:=NewSigner(key);if err!=nil{t.Fatal(err)}
 rec:=f19Record();bundle,err:=s.Sign([]Receipt{rec});if err!=nil{t.Fatal(err)}
 raw,err:=json.Marshal(bundle);if err!=nil{t.Fatal(err)}
 trust:=map[string]ed25519.PublicKey{KeyID(pub):pub}
 if err=Verify(raw,trust);err!=nil{t.Fatal("valid bundle rejected",err)}
 if err=Verify(raw,nil);err==nil{t.Fatal("self asserted key accepted")}
 for _,bad:=range []string{strings.Replace(string(raw),`"version":1`,`"version":1,"version":1`,1),strings.Replace(string(raw),`"version":1`,`"Version":1`,1),string(raw)+`{}`} {if Verify([]byte(bad),trust)==nil{t.Fatal("ambiguous encoding accepted")}}
 for _,modify:=range []func(*Bundle){
  func(b *Bundle){b.Receipts[0].Receipt.ProviderEffect="attempted_unknown"},
  func(b *Bundle){b.Receipts[0].Receipt.Principal="sha256:"+repeatHex("e")},
  func(b *Bundle){b.Receipts=nil},
  func(b *Bundle){b.Manifest.Count++},
  func(b *Bundle){b.Manifest.Purpose="proof of external effect"},
 }{
  var changed Bundle;_ = json.Unmarshal(raw,&changed);modify(&changed);bad,_:=json.Marshal(changed);if Verify(bad,trust)==nil{t.Fatal("tampering accepted")}
 }
 _,newKey,_:=ed25519.GenerateKey(rand.Reader);rotated,_:=NewSigner(newKey)
 next,_:=rotated.Sign([]Receipt{rec});nextRaw,_:=json.Marshal(next)
 if Verify(nextRaw,trust)==nil{t.Fatal("untrusted rotated key accepted")}
 nextPub:=newKey.Public().(ed25519.PublicKey);trust[KeyID(nextPub)]=nextPub
 if Verify(nextRaw,trust)!=nil||Verify(raw,trust)!=nil{t.Fatal("historical verification lost")}
 if _,err=s.Sign([]Receipt{rec,rec});err==nil{t.Fatal("duplicate receipt accepted")}
 rec.Operation="fixture@example.invalid";if _,err=s.Sign([]Receipt{rec});err==nil{t.Fatal("invalid operation accepted")}
}

func TestF19StrictHistoryEnvelope(t *testing.T){
 _,key,_:=ed25519.GenerateKey(rand.Reader);s,_:=NewSigner(key);proof,err:=s.Attest(f19Record());if err!=nil{t.Fatal(err)}
 raw,_:=json.Marshal(proof);h,err:=InspectHistory([]json.RawMessage{raw});if err!=nil{t.Fatal(err)}
 encoded,_:=json.Marshal(h)
 if _,err=ParseHistory(encoded);err!=nil{t.Fatal("valid history rejected")}
 for _,bad:=range []string{
  strings.Replace(string(encoded),`"head":`,`"head":"fixture","head":`,1),
  strings.Replace(string(encoded),`"head":`,`"Head":`,1),
  strings.Replace(string(encoded),`"head":`,`"extra":true,"head":`,1),
  string(encoded)+`{}`,
 }{if _,err=ParseHistory([]byte(bad));err==nil{t.Fatal("ambiguous history accepted")}}
}
