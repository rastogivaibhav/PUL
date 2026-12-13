package main

import(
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
