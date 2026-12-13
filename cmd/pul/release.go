package main

import (
 "crypto/ed25519"
 "crypto/rand"
 "encoding/base64"
 "fmt"
 "os"
 "path/filepath"

 "github.com/vaibhav/pul/internal/release"
)
func releaseCmd(args []string){
 fail:=func(){cliFailure("release operation failed: invalid input, trust or destination",5)}
 if len(args)==3&&args[0]=="keygen"{
  pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{fail()};defer clear(priv)
  if e=writeEvidenceFile(args[1],priv,0600);e!=nil{fail()}
  if e=writeEvidenceFile(args[2],pub,0644);e!=nil{cliFailure("public file creation failed; private key retained",7)}
  fmt.Println("release signing key created; retain private key offline");return
 }
 if len(args)!=7{cliFailure("usage: pul release keygen <new-private-file> <new-public-file> | bundle <version> <commit> <target> <binary> <source-root> <new-zip> | sign <version> <commit> <target> <archive> <private-file> <new-proof> | verify <version> <commit> <target> <archive> <proof> <trusted-public-file>",2)}
 meta:=release.Metadata{Version:args[1],Commit:args[2],Target:args[3]}
 switch args[0]{
 case "bundle","bundle-evidence":
  binary,e:=readRemoteRegularFile(args[4],release.MaxBundleBytes,false);if e!=nil{fail()}
  docs:=map[string][]byte{}
  names:=[]string{"README.md","THIRD_PARTY_NOTICES.md","third_party/aci/LICENSE"}
  if args[0]=="bundle-evidence"{names=append(names,"sbom.cdx.json","provenance.json")}
  if args[0]=="bundle-evidence"{
   names=append(names,"f09_smoke.py","INSTALL.md")
   if _,err:=os.Stat(filepath.Join(args[5],"LICENSE"));err==nil{names=append(names,"LICENSE")}else if !os.IsNotExist(err){fail()}
  }
  paths,e:=filepath.Glob(filepath.Join(args[5],"pul-integrations","*","pul.manifest.json"));if e!=nil{fail()}
  for _,p:=range paths{rel,e:=filepath.Rel(args[5],p);if e!=nil{fail()};names=append(names,filepath.ToSlash(rel))}
  size:=len(binary)
  for _,name:=range names{
   if !release.AllowedDocument(name)||len(docs)>=510||size>=release.MaxBundleBytes{fail()}
   raw,e:=readRemoteRegularFile(filepath.Join(args[5],filepath.FromSlash(name)),int64(release.MaxBundleBytes-size),false);if e!=nil{fail()}
   docs[name]=raw;size+=len(raw)
  }
  archive,e:=release.Bundle(meta,binary,docs);if e!=nil||writeReleaseFile(args[6],archive)!=nil{fail()}
  fmt.Println("deterministic release bundle written")
 case "sign":
  archive,e:=readRemoteRegularFile(args[4],release.MaxBundleBytes,false);if e!=nil{fail()}
  b,e:=readRemotePrivateFile(args[5],256);if e!=nil{fail()};defer clear(b)
  key,e:=base64.RawStdEncoding.Strict().DecodeString(string(b));if e!=nil{fail()};defer clear(key)
  proof,e:=release.Sign(archive,meta,ed25519.PrivateKey(key));if e!=nil||writeReleaseFile(args[6],proof)!=nil{fail()}
  fmt.Println("release archive signed")
 case "verify":
  archive,e:=readRemoteRegularFile(args[4],release.MaxBundleBytes,false);if e!=nil{fail()}
  proof,e:=readRemoteRegularFile(args[5],release.MaxProofBytes,false);if e!=nil{fail()}
  b,e:=readRemoteRegularFile(args[6],128,false);if e!=nil{fail()}
  pub,e:=base64.RawStdEncoding.Strict().DecodeString(string(b));if e!=nil||release.Verify(archive,proof,meta,ed25519.PublicKey(pub))!=nil{fail()}
  fmt.Println("verified exact release bytes, expected version, source commit and target against pinned public key")
 default:cliFailure("unknown release command",2)
 }
}
func writeReleaseFile(path string,raw []byte)error{
 f,e:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{return e}
 _,e=f.Write(raw);if e==nil{e=f.Sync()};if closeErr:=f.Close();e==nil{e=closeErr};if e!=nil{_ = os.Remove(path)};return e
}
