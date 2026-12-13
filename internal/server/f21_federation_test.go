package server

import(
 "crypto/ed25519"
 "crypto/rand"
 "encoding/base64"
 "net/http/httptest"
 "strings"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/federation"
)
func TestF21OperatorOnlyLocalFederationControl(t *testing.T){
 h:=f07Setup(t,"sqlite");_,key,_:=ed25519.GenerateKey(rand.Reader);pub,_,_:=ed25519.GenerateKey(rand.Reader)
 id:=federation.Identity(pub);node,e:=federation.New(key,[]federation.Peer{{ID:id,PublicKey:base64.RawStdEncoding.EncodeToString(pub),Endpoint:"https://peer.example.com",Expires:time.Now().Add(time.Hour).Unix()}},nil);if e!=nil{t.Fatal(e)}
 h.s.EnableFederation(node);handler:=h.s.Handler()
 call:=func(path,role,addr string)*httptest.ResponseRecorder{
  req:=httptest.NewRequest("POST",path,strings.NewReader("{}"));req.RemoteAddr=addr
  if role=="admin"{req.Header.Set("X-PUL-Admin-Token","fixture-admin")}else{req.Header.Set("Authorization","Bearer app-a")}
  w:=httptest.NewRecorder();handler.ServeHTTP(w,req);return w
 }
 route:="/v1/federation/peers/"+id+"/revoke"
 if w:=call(route,"a","127.0.0.1:1234");w.Code!=401{t.Fatal("app revoked peer")}
 if w:=call(route,"admin","192.0.2.1:1234");w.Code!=401{t.Fatal("nonlocal operator revoked peer")}
 if w:=call(route,"admin","127.0.0.1:1234");w.Code!=200{t.Fatal("operator revoke failed")}
 if node.Revoke(id){t.Fatal("peer remained trusted")}
}
