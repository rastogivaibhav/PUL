// Package signedevidence signs bounded, redacted receipt snapshots.
// Signatures attest to the export, not the time of execution or external effects.
package signedevidence

import(
 "bytes"
 "crypto"
 "crypto/rand"
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "regexp"
 "sort"
 "strings"
 "time"
)
const MaxBundleBytes=4<<20
const MaxReceipts=1000
const purpose="redacted receipt snapshot; not proof of external effect"
const ExecutionPurpose="receipt transition attestation; not proof of external effect"
var digestPattern=regexp.MustCompile("^sha256:[a-f0-9]{64}$")
var receiptPattern=regexp.MustCompile("^rec_[0-9]{1,20}$")
var operationPattern=regexp.MustCompile("^[a-z][a-z0-9_.-]{0,100}$")
var approvalPattern=regexp.MustCompile("^apr_pul_[a-f0-9]{64}$")
type Receipt struct{
 FederationDigest string `json:"federationDigest,omitempty"`
 ID string `json:"id"`
 Principal string `json:"principal"`
 Operation string `json:"operation"`
 Mode string `json:"mode"`
 Status string `json:"status"`
 ProviderEffect string `json:"providerEffect"`
 RequestDigest string `json:"requestDigest"`
 PolicyVersion string `json:"policyVersion"`
 ConnectorVersion string `json:"connectorVersion"`
 PolicyDecision string `json:"policyDecision"`
 ApprovalStatus string `json:"approvalStatus"`
 ApprovalDigest string `json:"approvalDigest,omitempty"`
 CreatedAt time.Time `json:"createdAt"`
 UpdatedAt time.Time `json:"updatedAt"`
}
type SignedReceipt struct{Receipt Receipt `json:"receipt"`;Signature string `json:"signature"`}
type Manifest struct{
 Version int `json:"version"`
 Purpose string `json:"purpose"`
 KeyID string `json:"keyId"`
 Scope string `json:"scope"`
 Count int `json:"count"`
 Truncated bool `json:"truncated"`
 ExportedAt time.Time `json:"exportedAt"`
 ReceiptDigests []string `json:"receiptDigests"`
 Sequence int `json:"sequence,omitempty"`
 Previous string `json:"previous,omitempty"`
}
type Bundle struct{Manifest Manifest `json:"manifest"`;Receipts []SignedReceipt `json:"receipts"`;Signature string `json:"signature"`}
type Signer struct{key crypto.Signer;pub ed25519.PublicKey;id string}
func Digest(b []byte)string{h:=sha256.Sum256(b);return "sha256:"+hex.EncodeToString(h[:])}
func KeyID(pub ed25519.PublicKey)string{return Digest(pub)}
func NewSigner(key ed25519.PrivateKey)(*Signer,error){
 if len(key)!=ed25519.PrivateKeySize{return nil,errors.New("invalid signing key")}
 reconstructed:=ed25519.NewKeyFromSeed(key.Seed());if !bytes.Equal(reconstructed,key){return nil,errors.New("invalid signing key")}
 return NewProviderSigner(append(ed25519.PrivateKey(nil),key...))
}
func oneOf(s string,choices ...string)bool{for _,v:=range choices{if s==v{return true}};return false}
func valid(r Receipt)bool{
 return (r.FederationDigest==""||digestPattern.MatchString(r.FederationDigest))&&receiptPattern.MatchString(r.ID)&&digestPattern.MatchString(r.Principal)&&operationPattern.MatchString(r.Operation)&&
 oneOf(r.Mode,"live","mock","replay","record")&&oneOf(r.Status,"completed","failed","approval_required","rejected","expired","cancelled","in_progress","uncertain","simulated")&&
 oneOf(r.ProviderEffect,"not_attempted","attempted_unknown","confirmed_success","confirmed_failure","none_simulated")&&
 digestPattern.MatchString(r.RequestDigest)&&digestPattern.MatchString(r.PolicyVersion)&&digestPattern.MatchString(r.ConnectorVersion)&&
 oneOf(r.PolicyDecision,"allow","deny","")&&oneOf(r.ApprovalStatus,"none","pending","approved","rejected","expired","cancelled","")&&
 (r.ApprovalDigest==""||digestPattern.MatchString(r.ApprovalDigest))&&!r.CreatedAt.IsZero()&&!r.UpdatedAt.IsZero()&&!r.UpdatedAt.Before(r.CreatedAt)
}
func canonical(v any,domain string)([]byte,error){
 b,e:=json.Marshal(v);if e!=nil{return nil,e}
 return append([]byte(domain+"\x00"),b...),nil
}
func(s *Signer) sign(v any,domain string)(signature string,err error){
 // A buggy injected provider must not escape the evidence boundary or hold
 // the governance lock on a panic. Never emit the provider panic value.
 defer func(){if recover()!=nil{signature="";err=errors.New("evidence signing failed")}}()
 b,e:=canonical(v,domain);if e!=nil{return "",e};raw,e:=s.key.Sign(rand.Reader,b,crypto.Hash(0));if e!=nil||!ed25519.Verify(s.pub,b,raw){return "",errors.New("evidence signing failed")};return base64.RawStdEncoding.EncodeToString(raw),nil
}
func(s *Signer) Sign(rows []Receipt)(Bundle,error){return s.SignScoped(rows,"operator",false)}
func(s *Signer) SignScoped(rows []Receipt,scope string,truncated bool)(Bundle,error){return s.signScoped(rows,scope,truncated,purpose,0,"")}
func(s *Signer) Attest(row Receipt)(Bundle,error){return s.AttestNext(row,1,"")}
func(s *Signer) AttestNext(row Receipt,sequence int,previous string)(Bundle,error){
 if sequence<1||sequence>MaxHistory||sequence==1&&previous!=""||sequence>1&&!digestPattern.MatchString(previous){return Bundle{},errors.New("invalid transition link")}
 return s.signScoped([]Receipt{row},row.Principal,false,ExecutionPurpose,sequence,previous)
}
func(s *Signer) signScoped(rows []Receipt,scope string,truncated bool,kind string,sequence int,previous string)(Bundle,error){
 var b Bundle
 if s==nil||len(rows)>MaxReceipts||!(scope=="operator"||digestPattern.MatchString(scope)){return b,errors.New("invalid evidence selection")}
 copyRows:=append([]Receipt(nil),rows...);sort.Slice(copyRows,func(i,j int)bool{return copyRows[i].ID<copyRows[j].ID})
 b.Manifest=Manifest{Version:1,Purpose:kind,KeyID:s.id,Scope:scope,Count:len(rows),Truncated:truncated,ExportedAt:time.Now().UTC(),ReceiptDigests:[]string{},Sequence:sequence,Previous:previous}
 b.Receipts=[]SignedReceipt{}
 for i,r:=range copyRows{
  r.CreatedAt=r.CreatedAt.UTC();r.UpdatedAt=r.UpdatedAt.UTC()
  if !valid(r)||i>0&&r.ID==copyRows[i-1].ID||scope!="operator"&&r.Principal!=scope{return Bundle{},errors.New("invalid or duplicate receipt")}
  sig,e:=s.sign(r,"pul-receipt-v1");if e!=nil{return Bundle{},e}
  row:=SignedReceipt{r,sig};raw,e:=canonical(row,"pul-signed-receipt-v1");if e!=nil{return Bundle{},e}
  b.Receipts=append(b.Receipts,row);b.Manifest.ReceiptDigests=append(b.Manifest.ReceiptDigests,Digest(raw))
 }
 sig,e:=s.sign(b.Manifest,"pul-manifest-v1");b.Signature=sig;return b,e
}
func verifySig(pub ed25519.PublicKey,v any,domain,sig string)bool{
 b,e:=canonical(v,domain);if e!=nil{return false};raw,e:=base64.RawStdEncoding.Strict().DecodeString(sig)
 return e==nil&&len(pub)==ed25519.PublicKeySize&&len(raw)==ed25519.SignatureSize&&ed25519.Verify(pub,b,raw)
}
// Reject unknown fields, case aliases, duplicate keys, trailing JSON and
// noncanonical time representations by comparing the compact encoding to the
// exact fixed-schema encoding. Whitespace outside strings is immaterial.
// Parse validates the canonical bounded schema without establishing signer
// trust. Safe to use when returning a persisted proof from untrusted storage.
func Parse(raw []byte)(Bundle,error){
 bad:=errors.New("invalid signed evidence format")
 if len(raw)==0||len(raw)>MaxBundleBytes{return Bundle{},bad}
 var b Bundle;d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if d.Decode(&b)!=nil||d.Decode(new(any))!=io.EOF{return Bundle{},bad}
 var compact bytes.Buffer;if json.Compact(&compact,raw)!=nil{return Bundle{},bad}
 canonicalJSON,e:=json.Marshal(b);if e!=nil||!bytes.Equal(compact.Bytes(),canonicalJSON){return Bundle{},bad}
 m:=b.Manifest
 if m.Version!=1||!oneOf(m.Purpose,purpose,ExecutionPurpose)||!digestPattern.MatchString(m.KeyID)||m.ExportedAt.IsZero()||m.ExportedAt.Location()!=time.UTC||m.Count!=len(b.Receipts)||m.Count>MaxReceipts||len(m.ReceiptDigests)!=m.Count||b.Receipts==nil||m.ReceiptDigests==nil||!(m.Scope=="operator"||digestPattern.MatchString(m.Scope)){return Bundle{},bad}
 if m.Purpose==ExecutionPurpose&&(m.Count!=1||m.Truncated||m.Scope=="operator"){return Bundle{},bad}
 if m.Purpose!=ExecutionPurpose&&(m.Sequence!=0||m.Previous!="")||m.Sequence<0||m.Sequence>MaxHistory||m.Sequence<=1&&m.Previous!=""||m.Sequence>1&&!digestPattern.MatchString(m.Previous){return Bundle{},bad}
 if !validSignature(b.Signature){return Bundle{},bad}
 for i,row:=range b.Receipts{
  r:=row.Receipt;if !valid(r)||r.CreatedAt.Location()!=time.UTC||r.UpdatedAt.Location()!=time.UTC||i>0&&strings.Compare(b.Receipts[i-1].Receipt.ID,r.ID)>=0||m.Scope!="operator"&&r.Principal!=m.Scope||!validSignature(row.Signature){return Bundle{},bad}
  data,e:=canonical(row,"pul-signed-receipt-v1");if e!=nil||Digest(data)!=m.ReceiptDigests[i]{return Bundle{},bad}
 }
 return b,nil
}
func validSignature(s string)bool{
 raw,e:=base64.RawStdEncoding.Strict().DecodeString(s);return e==nil&&len(raw)==ed25519.SignatureSize&&base64.RawStdEncoding.EncodeToString(raw)==s
}
func Verify(raw []byte,trust map[string]ed25519.PublicKey)error{
 bad:=errors.New("invalid or untrusted signed evidence")
 b,err:=Parse(raw);if err!=nil{return bad}
 pub:=trust[b.Manifest.KeyID]
 if len(pub)!=ed25519.PublicKeySize||KeyID(pub)!=b.Manifest.KeyID||!verifySig(pub,b.Manifest,"pul-manifest-v1",b.Signature){return bad}
 for _,row:=range b.Receipts{if !verifySig(pub,row.Receipt,"pul-receipt-v1",row.Signature){return bad}}
 return nil
}

// NewProviderSigner supports an injected Ed25519 crypto.Signer, including a
// compatible HSM/KMS adapter. It must be concurrency-safe and bounded by the
// caller; no cloud dependency or remote provider is bundled.
func NewProviderSigner(key crypto.Signer)(*Signer,error){
 if key==nil{return nil,errors.New("missing signing provider")};pub,ok:=key.Public().(ed25519.PublicKey);if !ok||len(pub)!=ed25519.PublicKeySize{return nil,errors.New("Ed25519 signing provider required")};p:=append(ed25519.PublicKey(nil),pub...);return &Signer{key:key,pub:p,id:KeyID(p)},nil
}
