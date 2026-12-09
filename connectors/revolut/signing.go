package revolut

import (
 "crypto/ed25519"
 "crypto/x509"
 "encoding/base64"
 "encoding/pem"
 "fmt"
 "net/http"
 "strconv"
 "strings"
 "time"
)

// Accept only unencrypted PKCS#8 Ed25519 PEM, as documented by Revolut.
// Never log the raw secret or parser errors containing secret material.
func(p *Provider)signingKey()(ed25519.PrivateKey,error){
 if p.secrets==nil{return nil,fmt.Errorf("Revolut sandbox signing key missing")}
 raw,ok,err:=p.secrets.Get("connector/revolut/signing_key")
 if err!=nil||!ok||len(raw)==0{return nil,fmt.Errorf("Revolut sandbox signing key missing")}
 block,rest:=pem.Decode([]byte(strings.TrimSpace(string(raw))))
 if block==nil||block.Type!="PRIVATE KEY"||len(strings.TrimSpace(string(rest)))!=0{return nil,fmt.Errorf("Revolut signing key must be an Ed25519 PKCS#8 PEM private key")}
 parsed,err:=x509.ParsePKCS8PrivateKey(block.Bytes)
 if err!=nil{return nil,fmt.Errorf("Revolut signing key invalid")}
 key,ok:=parsed.(ed25519.PrivateKey)
 if !ok||len(key)!=ed25519.PrivateKeySize{return nil,fmt.Errorf("Revolut signing key must be Ed25519")}
 return key,nil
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
