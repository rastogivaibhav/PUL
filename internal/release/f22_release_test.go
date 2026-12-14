package release

import (
 "archive/zip"
 "bytes"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/json"
 "strings"
 "testing"
)
func TestF22DeterministicSignedRelease(t *testing.T){
 meta:=Metadata{Version:"0.1.0-rc.1",Commit:strings.Repeat("a",40),Target:"linux-amd64"}
 docs:=map[string][]byte{"README.md":[]byte("fixture"),"THIRD_PARTY_NOTICES.md":[]byte("notice"),"third_party/aci/LICENSE":[]byte("license"),"pul-integrations/fixture/pul.manifest.json":[]byte("{}")}
 binary:=[]byte("controlled binary fixture")
 a,e:=Bundle(meta,binary,docs);if e!=nil{t.Fatal(e)}
 b,e:=Bundle(meta,binary,map[string][]byte{"pul-integrations/fixture/pul.manifest.json":docs["pul-integrations/fixture/pul.manifest.json"],"third_party/aci/LICENSE":docs["third_party/aci/LICENSE"],"THIRD_PARTY_NOTICES.md":docs["THIRD_PARTY_NOTICES.md"],"README.md":docs["README.md"]});if e!=nil||!bytes.Equal(a,b){t.Fatal("bundle is not reproducible",e)}
 zr,e:=zip.NewReader(bytes.NewReader(a),int64(len(a)));if e!=nil||len(zr.File)!=6{t.Fatal("unexpected archive")}
 for _,f:=range zr.File{if f.Name=="pul"&&f.Mode().Perm()!=0755{t.Fatal("binary mode missing")}}
 pub,priv,_:=ed25519.GenerateKey(rand.Reader)
 signed,e:=Sign(a,meta,priv);if e!=nil{t.Fatal(e)}
 second,e:=Sign(b,meta,priv);if e!=nil||!bytes.Equal(signed,second){t.Fatal("non-deterministic signing")}
 if e=Verify(a,signed,meta,pub);e!=nil{t.Fatal("valid release rejected",e)}
 altered:=append([]byte(nil),a...);altered[len(altered)/2]^=1
 otherPub,_,_:=ed25519.GenerateKey(rand.Reader)
 changed:=meta;changed.Commit=strings.Repeat("b",40)
 for _,case_:=range []struct{archive,proof []byte;meta Metadata;key ed25519.PublicKey}{
  {altered,signed,meta,pub},{a,signed,changed,pub},{a,signed,meta,otherPub},{a,append(signed,[]byte("{}")...),meta,pub},
  {a,bytes.Replace(signed,[]byte(`"schema":1`),[]byte(`"schema":1,"schema":1`),1),meta,pub},
 }{if Verify(case_.archive,case_.proof,case_.meta,case_.key)==nil{t.Fatal("tampered or untrusted release verified")}}
 if _,e=Sign(a,changed,priv);e==nil{t.Fatal("archive relabeling accepted")}
 for _,name:=range []string{"../escape","pul","release.json","pul-integrations/../pul.manifest.json","/absolute","pul-integrations/fixture/secret.json"}{
  if _,e=Bundle(meta,binary,map[string][]byte{name:[]byte("unsafe")});e==nil{t.Fatal("unsafe archive member accepted")}
 }
 for _,target:=range []string{"windows-arm64","../linux","linux/amd64"}{bad:=meta;bad.Target=target;if _,e=Bundle(bad,binary,docs);e==nil{t.Fatal("unsupported target")}}
 win:=meta;win.Target="windows-amd64";w,e:=Bundle(win,binary,docs);if e!=nil{t.Fatal(e)}
 zipFile,e:=zip.NewReader(bytes.NewReader(w),int64(len(w)));if e!=nil{t.Fatal(e)}
 found:=false;for _,f:=range zipFile.File{if f.Name=="pul.exe"{found=true}};if !found{t.Fatal("Windows executable missing")}
 var envelope Envelope;if json.Unmarshal(signed,&envelope)!=nil||envelope.Manifest.Metadata!=meta{t.Fatal("signed metadata missing")}
}

func TestF22CatalogueFreeBundle(t *testing.T){
 meta:=Metadata{Version:"0.1.0-rc.1",Commit:strings.Repeat("a",40),Target:"linux-amd64"}
 docs:=map[string][]byte{"README.md":[]byte("fixture"),"THIRD_PARTY_NOTICES.md":[]byte("notice"),"LICENSE":[]byte("MIT")}
 binary:=[]byte("core fixture")
 raw,e:=Bundle(meta,binary,docs);if e!=nil{t.Fatal(e)}
 pub,priv,_:=ed25519.GenerateKey(rand.Reader)
 proof,e:=Sign(raw,meta,priv);if e!=nil||Verify(raw,proof,meta,pub)!=nil{t.Fatal("core verification failed",e)}
 docs["pul-integrations/fixture/pul.manifest.json"]=[]byte("{}")
 if _,e=Bundle(meta,binary,docs);e==nil{t.Fatal("unattributed imported catalogue accepted")}
}

func TestF22EvidenceBundleRequiresLinkedNotices(t *testing.T){
 meta:=Metadata{Version:"0.1.0-rc.1",Commit:strings.Repeat("a",40),Target:"linux-amd64"}
 docs:=map[string][]byte{"README.md":[]byte("fixture"),"THIRD_PARTY_NOTICES.md":[]byte("notice"),"LICENSE":[]byte("MIT"),"sbom.cdx.json":[]byte("{}"),"provenance.json":[]byte("{}")}
 binary:=[]byte("core fixture")
 if _,e:=Bundle(meta,binary,docs);e==nil{t.Fatal("evidence bundle omitted linked notices")}
 docs["LINKED-LICENSES.txt"]=[]byte("fixture notice")
 docs["linked-licenses.json"]=[]byte("{}")
 raw,e:=Bundle(meta,binary,docs);if e!=nil{t.Fatal(e)}
 pub,priv,_:=ed25519.GenerateKey(rand.Reader)
 proof,e:=Sign(raw,meta,priv);if e!=nil||Verify(raw,proof,meta,pub)!=nil{t.Fatal("notice-bearing archive failed",e)}
}
