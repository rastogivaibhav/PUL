package signedevidence

import(
 "bytes"
 "io"
 "crypto/ed25519"
 "encoding/json"
 "errors"
)
const MaxHistory=8
const MaxProofBytes=8192
type History struct{
 Head string `json:"head"`
 Proofs []json.RawMessage `json:"proofs"`
}
// InspectHistory checks links and stable scope, but does not establish trust.
// Legacy unlinked proofs may form an explicit single-proof genesis only.
func InspectHistory(proofs []json.RawMessage)(History,error){
 bad:=errors.New("invalid evidence history")
 if len(proofs)==0||len(proofs)>MaxHistory{return History{},bad}
 var id,scope,previous string
 out:=History{Proofs:make([]json.RawMessage,0,len(proofs))}
 for i,raw:=range proofs{
  if len(raw)>MaxProofBytes{return History{},bad}
  b,e:=Parse(raw);if e!=nil||b.Manifest.Purpose!=ExecutionPurpose{return History{},bad}
  m:=b.Manifest;r:=b.Receipts[0].Receipt
  if i==0{id=r.ID;scope=r.Principal;if m.Sequence!=0&&m.Sequence!=1||m.Previous!=""{return History{},bad}}else if m.Sequence!=i+1||m.Previous!=previous||r.ID!=id||r.Principal!=scope{return History{},bad}
  canonical,e:=json.Marshal(b);if e!=nil{return History{},bad};previous=Digest(canonical);out.Proofs=append(out.Proofs,canonical)
 }
 out.Head=previous;return out,nil
}
// expectedHead must come from an independently retained checkpoint. A valid
// older prefix alone cannot prove that no later state existed.
func VerifyHistory(h History,trust map[string]ed25519.PublicKey,expectedHead string)error{
 checked,e:=InspectHistory(h.Proofs);if e!=nil||!digestPattern.MatchString(expectedHead)||checked.Head!=expectedHead||h.Head!=expectedHead{return errors.New("history or checkpoint mismatch")}
 for _,raw:=range checked.Proofs{if Verify(raw,trust)!=nil{return errors.New("untrusted transition proof")}}
 return nil
}

func ParseHistory(raw []byte)(History,error){
 bad:=errors.New("invalid evidence history envelope")
 if len(raw)==0||len(raw)>MaxHistory*MaxProofBytes+1024{return History{},bad}
 var h History;d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if d.Decode(&h)!=nil||d.Decode(new(any))!=io.EOF{return History{},bad}
 checked,e:=InspectHistory(h.Proofs);if e!=nil||h.Head!=checked.Head{return History{},bad}
 canonical,e:=json.Marshal(checked);var compact bytes.Buffer
 if e!=nil||json.Compact(&compact,raw)!=nil||!bytes.Equal(compact.Bytes(),canonical){return History{},bad}
 return checked,nil
}
