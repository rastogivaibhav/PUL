package revolut

import (
 "crypto/ed25519"
 "crypto/rand"
 "crypto/x509"
 "encoding/base64"
 "encoding/hex"
 "encoding/pem"
 "strings"
 "testing"
)

func TestSigningKeyEncodings(t *testing.T){
 _,key,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 der,err:=x509.MarshalPKCS8PrivateKey(key);if err!=nil{t.Fatal(err)}
 pemText:=string(pem.EncodeToMemory(&pem.Block{Type:"PRIVATE KEY",Bytes:der}))
 cases:=map[string][]byte{
 "pem":[]byte(pemText),
 "escaped":[]byte(strings.ReplaceAll(pemText,"\n","\\n")),
 "quoted":[]byte("\""+strings.ReplaceAll(pemText,"\n","\\n")+"\""),
 "windows":[]byte(strings.ReplaceAll(pemText,"\n","\r\n")),
 "bom":[]byte("\uFEFF"+pemText),
 "der":der,
 "base64-pem":[]byte(base64.StdEncoding.EncodeToString([]byte(pemText))),
 "base64-der":[]byte(base64.StdEncoding.EncodeToString(der)),
 "base64url-der":[]byte(base64.RawURLEncoding.EncodeToString(der)),
 "hex-der":[]byte(hex.EncodeToString(der)),
 "base64-seed":[]byte(base64.StdEncoding.EncodeToString(key.Seed())),
 "hex-seed":[]byte(hex.EncodeToString(key.Seed())),
 "expanded":[]byte(base64.StdEncoding.EncodeToString(key)),
 }
 for name,value:=range cases{t.Run(name,func(t *testing.T){got,_,err:=parseSigningKey(value);if err!=nil||!got.Equal(key){t.Fatal("valid key not recovered")}})}
 pubDER,err:=x509.MarshalPKIXPublicKey(key.Public());if err!=nil{t.Fatal(err)}
 badExpanded:=append([]byte(nil),key...);badExpanded[63]^=1
 for _,value:=range [][]byte{[]byte("sk_rev_test_example"),[]byte("private.pem"),pem.EncodeToMemory(&pem.Block{Type:"PUBLIC KEY",Bytes:pubDER}),[]byte(base64.StdEncoding.EncodeToString(pubDER)),[]byte(base64.StdEncoding.EncodeToString(badExpanded)),[]byte(pemText+"trailing"),[]byte(strings.Repeat("x",17000))}{if _,_,err:=parseSigningKey(value);err==nil{t.Fatal("invalid key accepted")}}
}
