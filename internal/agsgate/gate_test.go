package agsgate
import("crypto/ed25519";"crypto/rand";"crypto/sha256";"encoding/base64";"encoding/hex";"encoding/json";"testing";"time";"github.com/vaibhav/pul/internal/model")
func TestVerifySignedGrant(t *testing.T){
 pub,priv,_:=ed25519.GenerateKey(rand.Reader)
 enc:=base64.RawURLEncoding
 t.Setenv("PUL_AGS_ED25519_PUBLIC_KEY",enc.EncodeToString(pub));t.Setenv("PUL_AGS_TENANT","tenant");t.Setenv("PUL_AGS_BANKING_APP","app");t.Setenv("PUL_AGS_BANKING_AGENT","agent")
 req:=model.ExecutionRequest{Operation:"banking.starling.accounts",Caller:model.Caller{App:"app",Agent:"agent"},IdempotencyKey:"nonce"}
 body,_:=json.Marshal(req);h:=sha256.Sum256(body);now:=time.Now()
 base:=Claims{Issuer:"ags-sovereign",Audience:"pul-starling-sandbox-v1",Tenant:"tenant",App:"app",Agent:"agent",Operation:req.Operation,DecisionID:"d1",Verdict:"PERMIT",Nonce:"nonce",BodySHA256:hex.EncodeToString(h[:]),IssuedAt:now.Unix(),ExpiresAt:now.Unix()+30}
 sign:=func(c Claims)string{b,_:=json.Marshal(c);return enc.EncodeToString(b)+"."+enc.EncodeToString(ed25519.Sign(priv,b))}
 tok:=sign(base);if _,e:=Verify(tok,body,req,now);e!=nil{t.Fatal(e)}
 if _,e:=Verify(tok,append(append([]byte{},body...),byte(' ')),req,now);e==nil{t.Fatal("body tampering accepted")}
 if _,e:=Verify(tok,body,req,now.Add(time.Minute));e==nil{t.Fatal("expired grant accepted")}
 for _,change:=range []func(*Claims){func(c *Claims){c.Tenant="other"},func(c *Claims){c.Verdict="DENY"},func(c *Claims){c.Verdict="ESCALATE"},func(c *Claims){c.Audience="other"},func(c *Claims){c.Operation="banking.starling.balance"},func(c *Claims){c.Nonce="other"},func(c *Claims){c.ExpiresAt+=120}}{c:=base;change(&c);if _,e:=Verify(sign(c),body,req,now);e==nil{t.Fatal("invalid claims accepted")}}
 _,other,_:=ed25519.GenerateKey(rand.Reader);b,_:=json.Marshal(base);if _,e:=Verify(enc.EncodeToString(b)+"."+enc.EncodeToString(ed25519.Sign(other,b)),body,req,now);e==nil{t.Fatal("wrong signer accepted")}
}
