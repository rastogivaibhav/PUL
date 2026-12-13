// Package recording projects provider observations into bounded, non-raw evidence.
// It does not execute providers or grant authority to record.
package recording

import (
 "errors"
 "encoding/json"
 "math"
 "github.com/vaibhav/pul/internal/model"
)

var ErrInvalid = errors.New("invalid recording observation")
var ErrDrift = errors.New("connector contract drift")

type Observation struct {
 Version int `json:"version"`
 ContractDigest string `json:"contractDigest"`
 Outcome string `json:"outcome"`
 Count *int `json:"count,omitempty"`
}

// Project drops every provider field except a bounded numeric count. It never
// persists input, identifiers, headers, error messages or raw response bytes.
func Project(op model.Operation, outcome string, output map[string]any) (Observation,error) {
 if op.Name=="" || op.ExecutionMode!="native" {return Observation{},ErrInvalid}
 o:=Observation{Version:1,ContractDigest:model.Digest(op),Outcome:outcome}
 switch outcome {
 case "timeout","rate_limited","provider_error","malformed_response":
  if len(output)!=0{return Observation{},ErrInvalid}
 case "success":
  if value,ok:=output["count"];ok{
   var n float64
   switch v:=value.(type){case int:n=float64(v);case float64:n=v;case json.Number:var err error;n,err=v.Float64();if err!=nil{return Observation{},ErrInvalid};default:return Observation{},ErrInvalid}
   if math.IsNaN(n)||math.IsInf(n,0)||n<0||n>1000000||math.Trunc(n)!=n{return Observation{},ErrInvalid}
   count:=int(n);o.Count=&count
  }
 default:return Observation{},ErrInvalid
 }
 return o,nil
}

// CheckContract detects descriptor changes, not arbitrary upstream API changes.
func CheckContract(o Observation, op model.Operation) error {
 if o.Version!=1||o.ContractDigest!=model.Digest(op){return ErrDrift}
 return nil
}
