package main
import(
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/tls"
 "encoding/base64"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "log"
 "net"
 "net/http"
 "os"
 "path/filepath"
 "regexp"
 "time"
 "github.com/vaibhav/pul/internal/federation"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
 "github.com/vaibhav/pul/internal/signedevidence"
)
type federationConfig struct{
 Listen string `json:"listen"`
 Authority string `json:"authority"`
 KeyFile string `json:"keyFile"`
 PeersFile string `json:"peersFile"`
 TLSCert string `json:"tlsCert"`
 TLSKey string `json:"tlsKey"`
 InboundRoutesFile string `json:"inboundRoutesFile,omitempty"`
 OutboundRoutesFile string `json:"outboundRoutesFile,omitempty"`
}
type federationService struct{
 node *federation.Node
 server *http.Server
 listener net.Listener
 cert *remoteCertificate
 authority string
 execution bool
}
var invalidFederation=errors.New("invalid federation configuration")
func prepareFederation(path string,ops []model.Operation,vault secret.Store)(*federationService,error){
 if _,ok:=vault.(*secret.EncryptedFileStore);!ok{return nil,invalidFederation}
 raw,e:=readRemotePrivateFile(path,64<<10);if e!=nil{return nil,invalidFederation}
 var c federationConfig;d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if d.Decode(&c)!=nil||d.Decode(new(any))!=io.EOF{return nil,invalidFederation}
 b,e:=json.Marshal(c);var compact bytes.Buffer
 if e!=nil||json.Compact(&compact,raw)!=nil||!bytes.Equal(b,compact.Bytes())||!federation.ValidAuthority(c.Authority){return nil,invalidFederation}
 host,port,e:=net.SplitHostPort(c.Listen);if e!=nil||net.ParseIP(host)==nil||port==""{return nil,invalidFederation}
 for _,p:=range []string{c.KeyFile,c.PeersFile,c.TLSCert,c.TLSKey}{if !filepath.IsAbs(p){return nil,invalidFederation}}
 keyRaw,e:=readRemotePrivateFile(c.KeyFile,256);if e!=nil{return nil,invalidFederation};defer clear(keyRaw)
 key,e:=base64.RawStdEncoding.Strict().DecodeString(string(keyRaw));if e!=nil{return nil,invalidFederation};defer clear(key)
 if p:=os.Getenv("PUL_EVIDENCE_SIGNING_KEY_FILE");p!=""{
  evidenceRaw,e:=readRemotePrivateFile(p,256);if e!=nil{return nil,invalidFederation};defer clear(evidenceRaw)
  evidenceKey,e:=base64.RawStdEncoding.Strict().DecodeString(string(evidenceRaw));if e!=nil{return nil,invalidFederation};defer clear(evidenceKey)
  if bytes.Equal(key,evidenceKey){return nil,invalidFederation}
 }
 peersRaw,e:=readRemotePrivateFile(c.PeersFile,federation.MaxMessage);if e!=nil{return nil,invalidFederation}
 peers,e:=federation.ParsePeers(peersRaw);if e!=nil{return nil,invalidFederation}
 node,e:=federation.New(ed25519.PrivateKey(key),peers,ops);if e!=nil||node.UseRevocations(vault)!=nil{return nil,invalidFederation}
 execution:=c.InboundRoutesFile!=""||c.OutboundRoutesFile!=""
 if execution{
  var in []federation.DelegationRoute;var out []federation.OutboundRoute
  if c.InboundRoutesFile!=""{if !filepath.IsAbs(c.InboundRoutesFile){return nil,invalidFederation};raw,e:=readRemotePrivateFile(c.InboundRoutesFile,federation.MaxMessage);if e!=nil{return nil,invalidFederation};in,e=federation.ParseInboundRoutes(raw);if e!=nil{return nil,invalidFederation}}
  if c.OutboundRoutesFile!=""{if !filepath.IsAbs(c.OutboundRoutesFile){return nil,invalidFederation};raw,e:=readRemotePrivateFile(c.OutboundRoutesFile,federation.MaxMessage);if e!=nil{return nil,invalidFederation};out,e=federation.ParseOutboundRoutes(raw);if e!=nil{return nil,invalidFederation}}
  if len(in)+len(out)==0||node.InstallRoutes(vault,in,time.Now())!=nil||node.InstallOutboundRoutes(vault,out,ops,time.Now())!=nil{return nil,invalidFederation}
 }
 cert,e:=newRemoteCertificate(c.TLSCert,c.TLSKey,c.Authority);if e!=nil{return nil,invalidFederation}
 listener,e:=net.Listen("tcp",c.Listen);if e!=nil{return nil,invalidFederation}
 bounded:=newRemoteListener(listener,64)
 srv:=&http.Server{Handler:node.Handler(c.Authority),ReadHeaderTimeout:5*time.Second,ReadTimeout:10*time.Second,WriteTimeout:15*time.Second,IdleTimeout:15*time.Second,MaxHeaderBytes:16<<10,TLSConfig:&tls.Config{MinVersion:tls.VersionTLS12,GetCertificate:cert.get}}
 return &federationService{node:node,server:srv,listener:bounded,cert:cert,authority:c.Authority,execution:execution},nil
}
func(s *federationService)start(ctx context.Context)<-chan error{
 result:=make(chan error,1)
 go func(){result<-s.server.ServeTLS(s.listener,"","")}()
 go func(){ticker:=time.NewTicker(30*time.Second);defer ticker.Stop();for{select{case <-ctx.Done():return;case <-ticker.C:if s.cert.reload()!=nil{log.Print("federation certificate reload rejected")}}}}()
 return result
}
func(s *federationService)close(){_ = s.server.Close();_ = s.listener.Close()}
func federationKeygen(args []string){
 if len(args)!=2{cliFailure("usage: pul federation keygen <new-private-file> <new-public-file>",2)}
 pub,key,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{cliFailure("federation identity generation failed",7)};defer clear(key)
 if e=writeEvidenceFile(args[0],key,0600);e!=nil{cliFailure("federation private identity creation failed",7)}
 if e=writeEvidenceFile(args[1],pub,0644);e!=nil{cliFailure("federation public identity creation failed; private key retained",7)}
 fmt.Println(federation.Identity(pub))
}
var receiptIDPatternCLI=regexp.MustCompile("^rec_[0-9]{1,20}$")
func federationCmd(args []string){
 if len(args)==2&&(args[0]=="status"||args[0]=="envelope")&&receiptIDPatternCLI.MatchString(args[1]){get("/v1/federation/executions/"+args[1]+"/"+args[0]);return}
 if len(args)==1&&args[0]=="identity"{get("/v1/federation/identity");return}
 if len(args)==2&&(args[0]=="discover"||args[0]=="revoke")&&federation.ValidID(args[1]){post("/v1/federation/peers/"+args[1]+"/"+args[0],map[string]any{});return}
 cliFailure("usage: pul federation identity | discover <peer-id> | revoke <peer-id> | status <receipt-id> | envelope <receipt-id>",2)
}

func federationVerify(args []string){
 if len(args)!=9{cliFailure("usage: pul federation verify <envelope> <source-history> <destination-history> <source-runtime-pub> <destination-runtime-pub> <source-evidence-pub> <destination-evidence-pub> <source-head> <destination-head>",2)}
 raw,e:=readRemoteRegularFile(args[0],federation.MaxMessage,false);if e!=nil{cliFailure("delegation envelope unavailable",3)}
 // The HTTP/CLI representation may contain formatting whitespace.
 var compact bytes.Buffer;if json.Compact(&compact,raw)!=nil{cliFailure("invalid delegation envelope",3)}
 proof,e:=federation.ParseSignedDelegation(compact.Bytes());if e!=nil{cliFailure("invalid delegation envelope",3)}
 readHistory:=func(path string)signedevidence.History{
  raw,e:=readRemoteRegularFile(path,signedevidence.MaxHistory*signedevidence.MaxProofBytes+1024,false);if e!=nil{cliFailure("history unavailable",3)}
  h,e:=signedevidence.ParseHistory(raw);if e!=nil{cliFailure("invalid history",3)};return h
 }
 public:=func(path string)ed25519.PublicKey{
  b,e:=readRemoteRegularFile(path,128,false);if e!=nil{cliFailure("public key unavailable",3)}
  p,e:=base64.RawStdEncoding.Strict().DecodeString(string(b));if e!=nil||len(p)!=ed25519.PublicKeySize{cliFailure("invalid trusted public key",3)};return ed25519.PublicKey(p)
 }
 source,destination:=readHistory(args[1]),readHistory(args[2])
 trust:=federation.EvidenceTrust{SourceRuntime:public(args[3]),DestinationRuntime:public(args[4]),SourceEvidence:public(args[5]),DestinationEvidence:public(args[6])}
 linked,e:=federation.VerifyLinkedEvidence(proof,source,destination,trust,args[7],args[8]);if e!=nil{cliFailure("linked evidence integrity or trust verification failed",5)}
 out:=struct{Evidence federation.LinkedEvidence `json:"evidence"`;Limit string `json:"limit"`}{linked,"verified signatures and linkage; not proof of actual external provider effect"}
 _=json.NewEncoder(os.Stdout).Encode(out)
}
