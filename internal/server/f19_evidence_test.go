package server
import(
 "crypto/ed25519"
 "crypto/rand"
 "encoding/json"
 "testing"
 "github.com/vaibhav/pul/internal/signedevidence"
)
func TestF19ScopedSignedExport(t *testing.T){
 h:=f07Setup(t,"sqlite")
 pub,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 signer,err:=signedevidence.NewSigner(priv);if err!=nil{t.Fatal(err)}
 h.s.EnableEvidenceSigner(signer)
 h.handler=h.s.Handler()
 r:=h.run(t,"read","fixture-idempotency-secret",200)
 path:="/v1/evidence/signed"
 w:=h.call("GET",path,"","a");if w.Code!=200{t.Fatal("signed export failed",w.Code)}
 noFixtureLeak(t,w.Body.String())
 trust:=map[string]ed25519.PublicKey{signedevidence.KeyID(pub):pub}
 if err=signedevidence.Verify(w.Body.Bytes(),trust);err!=nil{t.Fatal("signed export invalid",err)}
 var b signedevidence.Bundle;if json.Unmarshal(w.Body.Bytes(),&b)!=nil||len(b.Receipts)!=1||b.Receipts[0].Receipt.ID!=r.ReceiptID{t.Fatal("wrong receipt")}
 if w=h.call("GET",path+"?app=a","","b");w.Code!=401{t.Fatal("scope forgery accepted")}
 if w=h.call("GET",path,"","b");w.Code!=200||json.Unmarshal(w.Body.Bytes(),&b)!=nil||len(b.Receipts)!=0{t.Fatal("foreign receipt disclosed")}
 if w=h.call("GET",path,"","");w.Code!=401{t.Fatal("anonymous signed export")}
 if h.c.calls.Load()!=1{t.Fatal("export dispatched provider")}
}
