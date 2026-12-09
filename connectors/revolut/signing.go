package revolut

import (
 "crypto/ed25519"
 "crypto/subtle"
 "encoding/hex"
 "crypto/x509"
 "encoding/base64"
 "encoding/pem"
 "fmt"
 "net/http"
 "strconv"
 "strings"
 "time"
)

// Accept Ed25519 keys only. Normalise common secret-storage encodings;
// never emit key contents, fingerprints, or parser input in diagnostics.
func(p *Provider)signingKey()(ed25519.PrivateKey,error){
 if p.secrets==nil{return nil,fmt.Errorf("Revolut sandbox signing key missing")}
 raw,ok,err:=p.secrets.Get("connector/revolut/signing_key")
 if err!=nil||!ok||len(raw)==0{return nil,fmt.Errorf("Revolut sandbox signing key missing")}
 key,_,err:=parseSigningKey(raw)
 return key,err
}
func parseSigningKey(raw []byte)(ed25519.PrivateKey,string,error){
 invalid:=func(format string)(ed25519.PrivateKey,string,error){return nil,format,fmt.Errorf("Revolut signing key rejected (%s); expected unencrypted Ed25519 private key",format)}
 if len(raw)>16384{return invalid("oversized")}
 text:=strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(raw)),"\uFEFF"))
 if len(text)>=2 && ((text[0]=='"'&&text[len(text)-1]=='"')||(text[0]=='\''&&text[len(text)-1]=='\'')){text=text[1:len(text)-1]}
 text=strings.ReplaceAll(text,"\\r\\n","\n")
 text=strings.ReplaceAll(text,"\\n","\n")
 text=strings.ReplaceAll(text,"\r\n","\n")
 text=strings.TrimSpace(text)
 parseDER:=func(der []byte)(ed25519.PrivateKey,bool){
 parsed,e:=x509.ParsePKCS8PrivateKey(der);if e!=nil{return nil,false}
 k,ok:=parsed.(ed25519.PrivateKey);return k,ok&&len(k)==ed25519.PrivateKeySize
 }
 parsePEM:=func(value string)(ed25519.PrivateKey,string,error){
  block,rest:=pem.Decode([]byte(value))
  if block==nil{return invalid("malformed PEM")}
  if block.Type!="PRIVATE KEY"||len(strings.TrimSpace(string(rest)))!=0||len(block.Headers)!=0{return invalid("unsupported PEM type or trailing content")}
  if k,ok:=parseDER(block.Bytes);ok{return k,"PKCS8 PEM",nil}
  return invalid("invalid or non-Ed25519 PKCS8")
 }
 if strings.HasPrefix(text,"-----BEGIN "){return parsePEM(text)}
 if k,ok:=parseDER(raw);ok{return k,"PKCS8 DER",nil}
 compact:=strings.Join(strings.Fields(text),"")
 // Support hex and Base64 encodings of PKCS#8 and raw Ed25519 seeds.
 // For expanded private keys validate that the embedded public key matches.
 var candidates [][]byte
 if decoded,e:=hex.DecodeString(compact);e==nil{candidates=append(candidates,decoded)}
 for _,enc:=range []*base64.Encoding{base64.StdEncoding.Strict(),base64.RawStdEncoding.Strict(),base64.URLEncoding.Strict(),base64.RawURLEncoding.Strict()}{
  if decoded,e:=enc.DecodeString(compact);e==nil{candidates=append(candidates,decoded)}
 }
 for _,decoded:=range candidates{
  if strings.HasPrefix(strings.TrimSpace(string(decoded)),"-----BEGIN "){return parsePEM(strings.TrimSpace(string(decoded)))}
  if k,ok:=parseDER(decoded);ok{return k,"encoded PKCS8 DER",nil}
 }
 for _,decoded:=range candidates{
  // An encoded public-key DER is not a private key; do not accept it as a seed.
  if len(decoded)==ed25519.SeedSize{return ed25519.NewKeyFromSeed(decoded),"encoded Ed25519 seed",nil}
  if len(decoded)==ed25519.PrivateKeySize{
   k:=ed25519.NewKeyFromSeed(decoded[:ed25519.SeedSize])
   if subtle.ConstantTimeCompare(k,decoded)==1{return k,"encoded Ed25519 expanded key",nil}
  }
 }
 return invalid("unrecognised encoding")
}

// https://developer.revolut.com/docs/guides/api-console/make-a-request
// Exact wire request: milliseconds + uppercase method + escaped path +
// raw query (no '?') + body (empty for this GET-only connector).
func(p *Provider)signRead(r *http.Request)error{
 if r.Method!=http.MethodGet||r.URL.Scheme!="https"||r.URL.Host!="sandbox-b2b.revolut.com"||r.Body!=nil{return fmt.Errorf("Revolut signer permits sandbox GET only")}
 key,err:=p.signingKey();if err!=nil{return err}
 ts:=strconv.FormatInt(time.Now().UnixMilli(),10)
 msg:=ts+r.Method+r.URL.EscapedPath()+r.URL.RawQuery
 sig:=ed25519.Sign(key,[]byte(msg))
 r.Header.Set("Revolut-Api-Timestamp",ts)
 r.Header.Set("Revolut-Api-Signature",base64.StdEncoding.EncodeToString(sig))
 return nil
}
