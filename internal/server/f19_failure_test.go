package server

import(
 "crypto"
 "crypto/ed25519"
 "crypto/rand"
 "errors"
 "io"
 "testing"
 "github.com/vaibhav/pul/internal/signedevidence"
)
type f19BrokenSigner struct{pub ed25519.PublicKey}
func(s f19BrokenSigner)Public()crypto.PublicKey{return s.pub}
func(s f19BrokenSigner)Sign(io.Reader,[]byte,crypto.SignerOpts)([]byte,error){return nil,errors.New("fixture-provider-secret")}
func TestF19SignerAndTelemetryFailureIsolation(t *testing.T){
 h:=f07Setup(t,"sqlite")
 pub,_,_:=ed25519.GenerateKey(rand.Reader);s,e:=signedevidence.NewProviderSigner(f19BrokenSigner{pub});if e!=nil{t.Fatal(e)}
 h.s.EnableEvidenceSigner(s);h.s.telemetry=nil;h.handler=h.s.Handler()
 result:=h.run(t,"read","fixture-failed-signer",200)
 if h.c.calls.Load()!=1{t.Fatal("signer altered execution")}
 w:=h.call("GET","/v1/evidence/attestation/"+result.ReceiptID,"","a");if w.Code!=409{t.Fatal("fabricated proof on signing failure")}
 noFixtureLeak(t,w.Body.String())
 if w=h.call("GET","/v1/telemetry","","a");w.Code!=200{t.Fatal("disabled telemetry broke handler")}
}

type f19PanickingSigner struct{pub ed25519.PublicKey}
func(s f19PanickingSigner)Public()crypto.PublicKey{return s.pub}
func(s f19PanickingSigner)Sign(io.Reader,[]byte,crypto.SignerOpts)([]byte,error){panic("fixture-provider-secret")}
func TestF19PanickingSignerPreservesGovernance(t *testing.T){
 h:=f07Setup(t,"sqlite")
 pub,_,_:=ed25519.GenerateKey(rand.Reader);s,e:=signedevidence.NewProviderSigner(f19PanickingSigner{pub});if e!=nil{t.Fatal(e)}
 h.s.EnableEvidenceSigner(s);h.handler=h.s.Handler()
 r:=h.run(t,"read","fixture-panic",200)
 if h.c.calls.Load()!=1{t.Fatal("signing panic altered dispatch")}
 if w:=h.call("GET","/v1/evidence/attestation/"+r.ReceiptID,"","a");w.Code!=409{t.Fatal("panic fabricated proof")}
 h.run(t,"deny","fixture-deny",403)
 if h.c.calls.Load()!=1{t.Fatal("signing panic bypassed denial")}
}
