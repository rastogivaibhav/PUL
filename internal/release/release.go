// Package release creates deterministic, bounded release archives and signs
// their exact bytes using a release-specific Ed25519 domain.
package release

import (
 "archive/zip"
 "bytes"
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "regexp"
 "sort"
 "time"
)

const MaxBundleBytes=128<<20
const MaxProofBytes=4096
const maxMemberBytes=96<<20
const maxMembers=512
var invalid=errors.New("invalid release archive, metadata or signature")
var semver=regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$`)
var commitPattern=regexp.MustCompile(`^[0-9a-f]{40}$`)
var cataloguePath=regexp.MustCompile(`^pul-integrations/[a-z0-9_]{1,80}/pul\.manifest\.json$`)
type Metadata struct {
 Version string `json:"version"`
 Commit string `json:"commit"`
 Target string `json:"target"`
}
type Manifest struct {
 Schema int `json:"schema"`
 Metadata Metadata `json:"metadata"`
 Size int `json:"size"`
 SHA256 string `json:"sha256"`
 KeyID string `json:"keyId"`
}
type Envelope struct {
 Manifest Manifest `json:"manifest"`
 Signature string `json:"signature"`
}
func valid(m Metadata)bool{
 if len(m.Version)>64||!semver.MatchString(m.Version)||!commitPattern.MatchString(m.Commit){return false}
 switch m.Target{case "linux-amd64","linux-arm64","darwin-amd64","darwin-arm64","windows-amd64":return true}
 return false
}
func binaryName(m Metadata)string{if m.Target=="windows-amd64"{return "pul.exe"};return "pul"}
func AllowedDocument(name string)bool{
 switch name{case "f09_smoke.py","INSTALL.md","LICENSE","LINKED-LICENSES.txt","linked-licenses.json":return true}
 switch name{case "sbom.cdx.json","provenance.json","README.md","THIRD_PARTY_NOTICES.md","third_party/aci/LICENSE":return true}
 return cataloguePath.MatchString(name)
}
func required(seen map[string]bool,m Metadata)bool{
 for _,name:=range []string{"release.json",binaryName(m),"README.md","THIRD_PARTY_NOTICES.md"}{if !seen[name]{return false}}
 for name:=range seen{if cataloguePath.MatchString(name)&&!seen["third_party/aci/LICENSE"]{return false}}
 if seen["provenance.json"]||seen["sbom.cdx.json"]{for _,name:=range []string{"provenance.json","sbom.cdx.json","LINKED-LICENSES.txt","linked-licenses.json","LICENSE"}{if !seen[name]{return false}}}
 return true
}
func Bundle(m Metadata,binary []byte,docs map[string][]byte)([]byte,error){
 if !valid(m)||len(binary)==0||len(binary)>maxMemberBytes||len(docs)+2>maxMembers{return nil,invalid}
 metadata,e:=json.Marshal(m);if e!=nil{return nil,invalid}
 members:=map[string][]byte{binaryName(m):binary,"release.json":metadata}
 size:=len(binary)+len(metadata)
 for name,raw:=range docs{if !AllowedDocument(name)||len(raw)==0||len(raw)>maxMemberBytes||size>MaxBundleBytes-len(raw){return nil,invalid};members[name]=raw;size+=len(raw)}
 names:=make([]string,0,len(members));seen:=map[string]bool{}
 for name:=range members{names=append(names,name);seen[name]=true}
 if !required(seen,m){return nil,invalid}
 sort.Strings(names)
 var buf bytes.Buffer
 w:=zip.NewWriter(&buf)
 for _,name:=range names{
  h:=&zip.FileHeader{Name:name,Method:zip.Store}
  h.SetModTime(time.Date(1980,1,1,0,0,0,0,time.UTC))
  if name==binaryName(m){h.SetMode(0755)}else{h.SetMode(0644)}
  f,e:=w.CreateHeader(h);if e!=nil{return nil,invalid};if _,e=f.Write(members[name]);e!=nil{return nil,invalid}
 }
 if e=w.Close();e!=nil||buf.Len()>MaxBundleBytes{return nil,invalid}
 return buf.Bytes(),nil
}
func inspect(raw []byte,m Metadata)error{
 if !valid(m)||len(raw)==0||len(raw)>MaxBundleBytes{return invalid}
 r,e:=zip.NewReader(bytes.NewReader(raw),int64(len(raw)));if e!=nil||len(r.File)>maxMembers{return invalid}
 seen:=map[string]bool{};var total uint64
 for _,f:=range r.File{
  if seen[f.Name]||!f.Mode().IsRegular()||f.Method!=zip.Store||f.UncompressedSize64==0||f.UncompressedSize64>maxMemberBytes||f.CompressedSize64!=f.UncompressedSize64{return invalid}
  seen[f.Name]=true;total+=f.UncompressedSize64;if total>MaxBundleBytes{return invalid}
  if f.Name!=binaryName(m)&&f.Name!="release.json"&&!AllowedDocument(f.Name){return invalid}
  want:=0644;if f.Name==binaryName(m){want=0755};if int(f.Mode().Perm())!=want{return invalid}
  rd,e:=f.Open();if e!=nil{return invalid}
  if f.Name=="release.json"{
   expected,_:=json.Marshal(m);data,e:=io.ReadAll(io.LimitReader(rd,1024));rd.Close()
   if e!=nil||!bytes.Equal(data,expected)||uint64(len(data))!=f.UncompressedSize64{return invalid}
  }else{
   count,e:=io.Copy(io.Discard,io.LimitReader(rd,int64(f.UncompressedSize64)+1));rd.Close()
   if e!=nil||uint64(count)!=f.UncompressedSize64{return invalid}
  }
 }
 if !required(seen,m){return invalid};return nil
}
func digest(raw []byte)string{sum:=sha256.Sum256(raw);return "sha256:"+hex.EncodeToString(sum[:])}
func manifest(raw []byte,m Metadata,pub ed25519.PublicKey)Manifest{return Manifest{1,m,len(raw),digest(raw),digest(pub)}}
func signingBytes(m Manifest)[]byte{raw,_:=json.Marshal(m);return append([]byte("pul-release-archive-v1\x00"),raw...)}
func Sign(raw []byte,m Metadata,key ed25519.PrivateKey)([]byte,error){
 if len(key)!=ed25519.PrivateKeySize||!bytes.Equal(ed25519.NewKeyFromSeed(key[:ed25519.SeedSize]),key)||inspect(raw,m)!=nil{return nil,invalid}
 mf:=manifest(raw,m,key.Public().(ed25519.PublicKey))
 return json.Marshal(Envelope{mf,base64.RawStdEncoding.EncodeToString(ed25519.Sign(key,signingBytes(mf)))})
}
func Verify(raw,proof []byte,expected Metadata,pub ed25519.PublicKey)error{
 if len(pub)!=ed25519.PublicKeySize||len(proof)==0||len(proof)>MaxProofBytes||!valid(expected)||len(raw)==0||len(raw)>MaxBundleBytes{return invalid}
 var env Envelope;var compact bytes.Buffer
 if json.Unmarshal(proof,&env)!=nil||json.Compact(&compact,proof)!=nil{return invalid}
 canonical,e:=json.Marshal(env);if e!=nil||!bytes.Equal(canonical,compact.Bytes())||env.Manifest!=manifest(raw,expected,pub){return invalid}
 sig,e:=base64.RawStdEncoding.Strict().DecodeString(env.Signature)
 if e!=nil||len(sig)!=ed25519.SignatureSize||!ed25519.Verify(pub,signingBytes(env.Manifest),sig){return invalid}
 return inspect(raw,expected)
}
