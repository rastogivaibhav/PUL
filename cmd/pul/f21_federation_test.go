package main

import(
 "bytes"
 "context"
 "crypto/tls"
 "crypto/x509"
 "io"
 "net"
 "net/http"
 "crypto/sha256"
 "encoding/hex"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/base64"
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/federation"
 "github.com/vaibhav/pul/internal/secret"
)
func TestF21PrivateFederationStartup(t *testing.T){
 t.Setenv("PUL_SECRET_KEY","");t.Setenv("PUL_EVIDENCE_SIGNING_KEY_FILE","")
 dir:=t.TempDir();now:=time.Now()
 _,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 pub,_,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 keyPath:=filepath.Join(dir,"identity.key");if e=writeEvidenceFile(keyPath,priv,0600);e!=nil{t.Fatal(e)}
 peer:=federation.Peer{ID:federation.Identity(pub),PublicKey:base64.RawStdEncoding.EncodeToString(pub),Endpoint:"https://peer.example.com",Expires:now.Add(time.Hour).Unix(),Exports:[]string{}}
 peers:=filepath.Join(dir,"peers.json");raw,_:=json.Marshal([]federation.Peer{peer});if e=os.WriteFile(peers,raw,0600);e!=nil{t.Fatal(e)}
 cp,kp:=f18CertFixture(t,dir,"node.example.com",1,now.Add(-time.Minute),now.Add(time.Hour))
 cfg:=federationConfig{Listen:"127.0.0.1:0",Authority:"node.example.com",KeyFile:keyPath,PeersFile:peers,TLSCert:cp,TLSKey:kp}
 config:=filepath.Join(dir,"federation.json");raw,_=json.Marshal(cfg);if e=os.WriteFile(config,raw,0600);e!=nil{t.Fatal(e)}
 vault,e:=secret.NewEncryptedFileStore(filepath.Join(dir,"vault.json"));if e!=nil{t.Fatal(e)}
 service,e:=prepareFederation(config,nil,vault);if e!=nil{t.Fatal(e)};service.close()
 if service.node.ID()!=federation.Identity(priv.Public().(ed25519.PublicKey)){t.Fatal("wrong runtime identity")}
 cfg.Authority="wrong.example.com";raw,_=json.Marshal(cfg);if e=os.WriteFile(config,raw,0600);e!=nil{t.Fatal(e)}
 if s,e:=prepareFederation(config,nil,vault);e==nil{s.close();t.Fatal("mismatched TLS identity accepted")}
 cfg.Authority="node.example.com";raw,_=json.Marshal(cfg);if e=os.WriteFile(config,raw,0600);e!=nil{t.Fatal(e)}
 t.Setenv("PUL_EVIDENCE_SIGNING_KEY_FILE",keyPath)
 if s,e:=prepareFederation(config,nil,vault);e==nil{s.close();t.Fatal("shared evidence/federation key accepted")}
}

func TestF21ActualConfiguredTLSListener(t *testing.T){
 t.Setenv("PUL_SECRET_KEY","");t.Setenv("PUL_EVIDENCE_SIGNING_KEY_FILE","")
 dir:=t.TempDir();now:=time.Now()
 ownPub,ownKey,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 peerPub,peerKey,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 keyPath:=filepath.Join(dir,"identity.key");if e=writeEvidenceFile(keyPath,ownKey,0600);e!=nil{t.Fatal(e)}
 peer:=federation.Peer{ID:federation.Identity(peerPub),PublicKey:base64.RawStdEncoding.EncodeToString(peerPub),Endpoint:"https://peer.example.com",Expires:now.Add(time.Hour).Unix(),Exports:[]string{}}
 peers:=filepath.Join(dir,"peers.json");raw,_:=json.Marshal([]federation.Peer{peer});if e=os.WriteFile(peers,raw,0600);e!=nil{t.Fatal(e)}
 cp,kp:=f18CertFixture(t,dir,"node.example.com",1,now.Add(-time.Minute),now.Add(time.Hour))
 cfg:=federationConfig{Listen:"127.0.0.1:0",Authority:"node.example.com",KeyFile:keyPath,PeersFile:peers,TLSCert:cp,TLSKey:kp}
 config:=filepath.Join(dir,"federation.json");raw,_=json.Marshal(cfg);if e=os.WriteFile(config,raw,0600);e!=nil{t.Fatal(e)}
 vault,e:=secret.NewEncryptedFileStore(filepath.Join(dir,"vault.json"));if e!=nil{t.Fatal(e)}
 svc,e:=prepareFederation(config,nil,vault);if e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel();done:=svc.start(ctx);defer func(){svc.close();<-done}()
 pem,e:=os.ReadFile(cp);if e!=nil{t.Fatal(e)};roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM(pem){t.Fatal("test certificate unavailable")}
 tr:=&http.Transport{TLSClientConfig:&tls.Config{RootCAs:roots,MinVersion:tls.VersionTLS12},DialContext:func(ctx context.Context,network,address string)(net.Conn,error){if address!="node.example.com:443"{t.Error("wrong destination");return nil,context.Canceled};return (&net.Dialer{}).DialContext(ctx,network,svc.listener.Addr().String())}};defer tr.CloseIdleConnections()
 client:=&http.Client{Transport:tr,Timeout:5*time.Second}
 var nonce [32]byte;if _,e=rand.Read(nonce[:]);e!=nil{t.Fatal(e)}
 issued:=time.Now().Unix()
 payload:=federation.Challenge{Version:1,From:peer.ID,To:federation.Identity(ownPub),Nonce:hex.EncodeToString(nonce[:]),Issued:issued,Expires:issued+30}
 message,_:=json.Marshal(payload)
 req:=federation.Request{Payload:payload,Signature:base64.RawStdEncoding.EncodeToString(ed25519.Sign(peerKey,append([]byte("pul-federation-discovery-request-v1\x00"),message...)))}
 raw,_=json.Marshal(req)
 response,e:=client.Post("https://node.example.com"+federation.DiscoveryPath,"application/json",bytes.NewReader(raw));if e!=nil{t.Fatal(e)}
 body,e:=io.ReadAll(response.Body);response.Body.Close();if e!=nil||response.StatusCode!=200{t.Fatal("configured listener did not accept signed TLS discovery")}
 var reply federation.Reply;if json.Unmarshal(body,&reply)!=nil{t.Fatal("malformed discovery reply")}
 sig,e:=base64.RawStdEncoding.Strict().DecodeString(reply.Signature);message,_=json.Marshal(reply.Payload)
 digest:=sha256.Sum256(raw)
 if e!=nil||!ed25519.Verify(ownPub,append([]byte("pul-federation-discovery-response-v1\x00"),message...),sig)||reply.Payload.RequestDigest!="sha256:"+hex.EncodeToString(digest[:])||reply.Payload.To!=peer.ID||reply.Payload.From!=federation.Identity(ownPub)||reply.Payload.Capabilities==nil||len(reply.Payload.Capabilities)!=0{t.Fatal("configured listener did not bind signed reply")}
 for _,route:=range []string{"/v1/execute","/v1/federation/identity","/v1/apps","/admin"}{
  res,e:=client.Post("https://node.example.com"+route,"application/json",bytes.NewReader([]byte("{}")));if e!=nil{t.Fatal(e)};res.Body.Close();if res.StatusCode!=404{t.Fatal("runtime surface exposed over federation listener")}
 }
 response,e=client.Post("https://node.example.com"+federation.DiscoveryPath,"application/json",bytes.NewReader(raw));if e!=nil{t.Fatal(e)};response.Body.Close();if response.StatusCode!=403{t.Fatal("configured listener accepted replay")}
}
