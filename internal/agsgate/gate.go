// Package agsgate verifies one-time, action-bound Ed25519 grants issued by AGS.
package agsgate

import (
 "context"
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "os"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
)
type Claims struct {
 Issuer string `json:"iss"`
 Audience string `json:"aud"`
 Tenant string `json:"tenant"`
 App string `json:"app"`
 Agent string `json:"agent"`
 Operation string `json:"operation"`
 DecisionID string `json:"decision_id"`
 Verdict string `json:"verdict"`
 Nonce string `json:"nonce"`
 BodySHA256 string `json:"body_sha256"`
 IssuedAt int64 `json:"iat"`
 ExpiresAt int64 `json:"exp"`
}
type ctxKey struct{}
func WithVerifiedGrant(ctx context.Context,c Claims) context.Context {return context.WithValue(ctx,ctxKey{},c)}
func VerifiedGrant(ctx context.Context)(Claims,bool){c,ok:=ctx.Value(ctxKey{}).(Claims);return c,ok}
func Verify(token string,body []byte,req model.ExecutionRequest,now time.Time)(Claims,error){
 fail:=func()(Claims,error){return Claims{},fmt.Errorf("missing or invalid AGS execution grant")}
 if len(token)>8192 || !strings.HasPrefix(req.Operation,"banking.revolut.") {return fail()}
 tenant,app,agent:=os.Getenv("PUL_AGS_TENANT"),os.Getenv("PUL_AGS_BANKING_APP"),os.Getenv("PUL_AGS_BANKING_AGENT")
 if tenant==""||app==""||agent==""||req.Caller.App!=app||req.Caller.Agent!=agent{return fail()}
 enc:=base64.RawURLEncoding.Strict()
 pub,err:=enc.DecodeString(os.Getenv("PUL_AGS_ED25519_PUBLIC_KEY"));if err!=nil||len(pub)!=ed25519.PublicKeySize{return fail()}
 parts:=strings.Split(token,".");if len(parts)!=2{return fail()}
 payload,e:=enc.DecodeString(parts[0]);sig,e2:=enc.DecodeString(parts[1])
 if e!=nil||e2!=nil||len(sig)!=ed25519.SignatureSize||!ed25519.Verify(ed25519.PublicKey(pub),payload,sig){return fail()}
 var c Claims
 if json.Unmarshal(payload,&c)!=nil{return fail()}
 h:=sha256.Sum256(body);n:=now.Unix()
 if c.Issuer!="ags-sovereign"||c.Audience!="pul-revolut-sandbox-v1"||c.Tenant!=tenant||c.App!=app||c.Agent!=agent||c.Operation!=req.Operation||c.DecisionID==""||c.Nonce==""||len(c.Nonce)>128||c.Nonce!=req.IdempotencyKey||c.BodySHA256!=hex.EncodeToString(h[:])||c.IssuedAt<=0||c.IssuedAt>n+5||c.ExpiresAt<=n||c.ExpiresAt<=c.IssuedAt||c.ExpiresAt-c.IssuedAt>60||(c.Verdict!="PERMIT"&&c.Verdict!="PERMIT_LOG"){return fail()}
 return c,nil
}
