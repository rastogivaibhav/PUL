// Package fixtures contains no network or credential dependencies.
package fixtures

import (
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "os"
 "regexp"
 "strings"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
)

const MaxBytes=1<<20
var ErrMissing=errors.New("fixture_missing")
var ErrInvalid=errors.New("fixture_invalid")
var label=regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$")
var digest=regexp.MustCompile("^sha256:[0-9a-f]{64}$")
var syntheticID=regexp.MustCompile("^fixture-[a-z0-9-]{1,60}$")
type Response struct {
 Count *int `json:"count,omitempty"`
 IDs []string `json:"ids,omitempty"`
}
type Fixture struct {
 Version int `json:"version"`
 App string `json:"app"`
 Namespace string `json:"namespace"`
 Operation string `json:"operation"`
 ConnectorVersion string `json:"connectorVersion"`
 RequestDigest string `json:"requestDigest"`
 Input map[string]any `json:"input"`
 Response Response `json:"response"`
 Status string `json:"status"`
 ErrorCode string `json:"errorCode,omitempty"`
 Source string `json:"source"`
 Sanitized bool `json:"sanitized"`
}
type Catalog struct{ entries map[string]Fixture; ordered []Fixture }
func ValidNamespace(s string)bool{return label.MatchString(s)}
func Key(op model.Operation,namespace string,input map[string]any)string{
 return model.Digest([]any{"pul-fixture-v1",op.Name,op.Version,model.Digest(op),namespace,input})
}
func validResponse(f Fixture)bool{
 if f.Status=="failure"{return f.Response.Count==nil&&len(f.Response.IDs)==0&&(f.ErrorCode=="fixture_timeout"||f.ErrorCode=="fixture_rate_limited"||f.ErrorCode=="fixture_provider_error"||f.ErrorCode=="fixture_malformed_response")}
 if f.Status!="success"||f.ErrorCode!=""||len(f.Response.IDs)>100{return false}
 if f.Response.Count!=nil&&(*f.Response.Count<0||*f.Response.Count>1000000){return false}
 for _,id:=range f.Response.IDs{if !syntheticID.MatchString(id){return false}}
 return true
}
// The fixture file itself is an operator-selected synthetic artefact. No
// request path, user-controlled file read, or recorded production payload.
func Load(path string,ops []model.Operation)(*Catalog,error){
 info,err:=os.Lstat(path);if err!=nil||!info.Mode().IsRegular()||info.Size()>MaxBytes{return nil,ErrInvalid}
 file,err:=os.Open(path);if err!=nil{return nil,ErrInvalid};defer file.Close()
 raw,err:=io.ReadAll(io.LimitReader(file,MaxBytes+1));if err!=nil{return nil,ErrInvalid}
 return Parse(raw,ops)
}
func Parse(raw []byte,ops []model.Operation)(*Catalog,error){
 if len(raw)==0||len(raw)>MaxBytes||!uniqueJSON(raw){return nil,ErrInvalid}
 dec:=json.NewDecoder(bytes.NewReader(raw));dec.DisallowUnknownFields()
 var rows []Fixture;if dec.Decode(&rows)!=nil||len(rows)==0||len(rows)>512{return nil,ErrInvalid}
 known:=map[string]model.Operation{};for _,op:=range ops{known[op.Name]=op}
 cat:=&Catalog{entries:map[string]Fixture{}}
 for _,f:=range rows{
  op,ok:=known[f.Operation]
  if !ok||op.ExecutionMode!="native"||f.Version!=1||f.Source!="synthetic"||!f.Sanitized||!label.MatchString(f.App)||!label.MatchString(f.Namespace)||f.Input==nil||f.ConnectorVersion!=model.Digest(op)||!digest.MatchString(f.RequestDigest)||f.RequestDigest!=Key(op,f.Namespace,f.Input)||connector.ValidateInput(op,f.Input)!=nil||!validResponse(f){return nil,ErrInvalid}
  k:=f.App+"|"+f.RequestDigest;if _,exists:=cat.entries[k];exists{return nil,ErrInvalid};cat.entries[k]=f;cat.ordered=append(cat.ordered,f)
 }
 return cat,nil
}
func uniqueJSON(raw []byte)bool{
 d:=json.NewDecoder(bytes.NewReader(raw))
 var walk func(int)bool
 walk=func(depth int)bool{
  if depth>32{return false};tok,err:=d.Token();if err!=nil{return false};delim,ok:=tok.(json.Delim);if !ok{return true}
  switch delim{
  case '{':keys:=map[string]bool{};for d.More(){key,err:=d.Token();s,ok:=key.(string);s=strings.ToLower(s);if err!=nil||!ok||keys[s]{return false};keys[s]=true;if !walk(depth+1){return false}}
  case '[':for d.More(){if !walk(depth+1){return false}}
  default:return false
  };_,err=d.Token();return err==nil
 }
 if !walk(0){return false};_,err:=d.Token();return err==io.EOF
}
func(c *Catalog) Lookup(req model.ExecutionRequest,op model.Operation)(Fixture,error){
 if c==nil||!label.MatchString(req.FixtureNamespace)||req.Caller.App==""||(req.Mode!="mock"&&req.Mode!="replay"){return Fixture{},ErrInvalid}
 k:=req.Caller.App+"|"+Key(op,req.FixtureNamespace,req.Input);f,ok:=c.entries[k];if !ok{return Fixture{},ErrMissing}
 // Return a deep copy: the catalogue is immutable even to embedded callers.
 raw,_:=json.Marshal(f);var out Fixture;if json.Unmarshal(raw,&out)!=nil{return Fixture{},ErrInvalid};return out,nil
}
func(c *Catalog) Entries()[]Fixture{
 raw,_:=json.Marshal(c.ordered);var out []Fixture;_ = json.Unmarshal(raw,&out);return out
}
func(f Fixture) Output(mode string)map[string]any{
 result:=map[string]any{}
 if f.Response.Count!=nil{result["count"]=*f.Response.Count};if f.Response.IDs!=nil{result["ids"]=append([]string(nil),f.Response.IDs...)}
 return map[string]any{"mode":mode,"fixtureDigest":f.RequestDigest,"source":"synthetic","simulated":true,"result":result}
}
