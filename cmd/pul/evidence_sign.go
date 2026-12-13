package main
import(
 "crypto/ed25519"
 "crypto/rand"
 "encoding/base64"
 "fmt"
 "os"
 "github.com/vaibhav/pul/internal/signedevidence"
)
func evidenceCmd(args []string){
 if len(args)==3&&args[0]=="keygen"{
  pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{cliFailure("key generation failed",7)}
  if e=writeEvidenceFile(args[1],priv,0600);e!=nil{cliFailure("private key creation failed",7)}
  if e=writeEvidenceFile(args[2],pub,0644);e!=nil{cliFailure("public key creation failed; private key retained",7)}
  fmt.Println(signedevidence.KeyID(pub));return
 }
 if len(args)>=4&&args[0]=="verify-history"{
  raw,e:=readRemoteRegularFile(args[1],signedevidence.MaxHistory*signedevidence.MaxProofBytes+1024,false);if e!=nil{cliFailure("history unavailable",3)}
  h,e:=signedevidence.ParseHistory(raw);if e!=nil{cliFailure("invalid history",3)}
  trust:=loadEvidenceTrust(args[3:]);if signedevidence.VerifyHistory(h,trust,args[2])!=nil{cliFailure("history or external checkpoint verification failed",5)}
  fmt.Println("verified retained proof history against independently supplied checkpoint");return
 }
 if len(args)>=3&&args[0]=="verify"{
  raw,e:=readRemoteRegularFile(args[1],signedevidence.MaxBundleBytes,false);if e!=nil{cliFailure("evidence file unavailable",3)}
  trust:=loadEvidenceTrust(args[2:])
  if signedevidence.Verify(raw,trust)!=nil{cliFailure("evidence integrity or trust verification failed",5)}
  fmt.Println("verified signed evidence; not proof of external provider effect");return
 }
 cliFailure("usage: pul evidence keygen <new-private-file> <new-public-file> | verify <bundle> <trusted-public-file> [additional-public-files] | verify-history <history> <pinned-head> <trusted-public-file> [additional-public-files]",2)
}
func writeEvidenceFile(path string,raw []byte,mode os.FileMode)error{
 f,e:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,mode);if e!=nil{return e}
 _,e=f.WriteString(base64.RawStdEncoding.EncodeToString(raw));if e==nil{e=f.Sync()};if closeErr:=f.Close();e==nil{e=closeErr};if e!=nil{_ = os.Remove(path)};return e
}
func loadEvidenceSigner(path string)(*signedevidence.Signer,error){
 b,e:=readRemotePrivateFile(path,256);if e!=nil{return nil,e}
 defer clear(b)
 raw,e:=base64.RawStdEncoding.Strict().DecodeString(string(b));if e!=nil{return nil,e};defer clear(raw)
 return signedevidence.NewSigner(ed25519.PrivateKey(raw))
}

func loadEvidenceTrust(paths []string)map[string]ed25519.PublicKey{
 trust:=map[string]ed25519.PublicKey{}
 for _,path:=range paths{b,e:=readRemoteRegularFile(path,128,false);if e!=nil{cliFailure("public key unavailable",3)};p,e:=base64.RawStdEncoding.Strict().DecodeString(string(b));if e!=nil||len(p)!=ed25519.PublicKeySize{cliFailure("invalid trusted public key",3)};trust[signedevidence.KeyID(p)]=p};return trust
}
