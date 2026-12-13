package openapigen

import(
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/outbound"
 "github.com/vaibhav/pul/internal/pack"
)

var reviewError=errors.New("reviewed pack unavailable or invalid")
// The digest binds the entire generated manifest, including exact source
// bytes, endpoints and schemas, to the explicit bearer-only profile.
func ReviewDigest(m pack.Manifest)string{return model.Digest([]any{"pul-reviewed-pack-v1","operator_bound_bearer",m})}
type Reviewed struct{provider,digest,token string;ops []pack.OperationSpec;client *http.Client}
func Review(raw []byte,provider,expected string)(*Reviewed,error){
 m,e:=Generate(raw,provider);if e!=nil||!connector.ValidReviewDigest(expected)||ReviewDigest(m)!=expected{return nil,reviewError}
 p:=&Reviewed{provider:provider,digest:expected}
 for _,spec:=range m.Operations{
  // Conservative initial execution subset. No GET body, no ambiguous
  // generated tool name, no automatic auth scheme interpretation.
  if len(spec.Operation.Name)>100||len(strings.NewReplacer("_","_u",".","_d","-","_h").Replace(spec.Operation.Name))+7>128{return nil,reviewError}
  props,_:=spec.Operation.InputSchema["properties"].(map[string]any)
  if _,ok:=props["body"];ok&&(spec.Rest.Method=="GET"||spec.Rest.Method=="HEAD"||spec.Rest.Method=="OPTIONS"){return nil,reviewError}
  spec.Operation.ReviewDigest=expected;spec.Operation.Version="legacy-v1";spec.Operation.ExecutionMode="native";spec.Operation.Maturity=pack.MaturityAuthBound;spec.Operation.AuthSchemes=[]string{"operator_bound_bearer"}
  p.ops=append(p.ops,spec)
 }
 return p,nil
}
func(p *Reviewed)Provider()string{return p.provider}
func(p *Reviewed)Digest()string{return p.digest}
func(p *Reviewed)Operations()[]model.Operation{
 out:=[]model.Operation{};for _,spec:=range p.ops{out=append(out,spec.Operation)}
 raw,_:=json.Marshal(out);var cloned []model.Operation;_ = json.Unmarshal(raw,&cloned);return cloned
}
func(p *Reviewed)Scoped(token string)*Reviewed{clone:=*p;clone.token=token;return &clone}
// Reviewed bearer profiles have no trusted provider account verification
// endpoint. The connection manager records an operator-bound local identity.
func(p *Reviewed)VerifyIdentity(context.Context)(string,[]string,error){return "",nil,reviewError}
func(p *Reviewed)Health(context.Context)error{return errors.New("reviewed pack requires named connection; external identity not verified")}
func(p *Reviewed)Execute(ctx context.Context,req model.ExecutionRequest)(map[string]any,error){
 if !connector.ValidReviewedBearer(p.token)||req.Mode!=""&&req.Mode!="live"{return nil,reviewError}
 var selected *pack.OperationSpec
 for i:=range p.ops{if p.ops[i].Operation.Name==req.Operation{selected=&p.ops[i];break}}
 if selected==nil||connector.ValidateInput(selected.Operation,req.Input)!=nil{return nil,reviewError}
 path:=selected.Rest.Path
 if params,ok:=req.Input["path"].(map[string]any);ok{for k,v:=range params{value,ok:=connector.ReviewedPathValue(v);if !ok{return nil,reviewError};path=strings.ReplaceAll(path,"{"+k+"}",value)}}
 if _,e:=safePath(path,false);e!=nil{return nil,reviewError}
 u,e:=url.Parse(selected.Rest.ServerURL+path);if e!=nil{return nil,reviewError}
 q:=url.Values{};if params,ok:=req.Input["query"].(map[string]any);ok{for k,v:=range params{value,ok:=connector.ReviewedScalar(v);if !ok{return nil,reviewError};q.Set(k,value)}};u.RawQuery=q.Encode()
 if len(u.String())>8192||outbound.Allowed(u.String(),selected.Operation.AllowedHosts)!=nil{return nil,reviewError}
 var body io.Reader
 if v,ok:=req.Input["body"];ok{raw,e:=json.Marshal(v);if e!=nil||len(raw)>outbound.MaxRequestBytes{return nil,reviewError};body=bytes.NewReader(raw)}
 httpReq,e:=http.NewRequestWithContext(ctx,selected.Rest.Method,u.String(),body);if e!=nil{return nil,reviewError}
 httpReq.Header.Set("Authorization","Bearer "+p.token);httpReq.Header.Set("Accept","application/json");if body!=nil{httpReq.Header.Set("Content-Type","application/json")}
 client:=p.client;if client==nil{client=outbound.Client(20*time.Second,selected.Operation.AllowedHosts...)}
 resp,e:=client.Do(httpReq);if e!=nil{return nil,errors.New("reviewed provider request failed")};defer resp.Body.Close()
 raw,e:=outbound.ReadBounded(resp.Body,64<<10);if e!=nil{return nil,e}
 if resp.StatusCode<200||resp.StatusCode>=300{return nil,connector.HTTPError("reviewed",resp.StatusCode)}
 if resp.StatusCode!=204&&selected.Rest.Method!="HEAD"&&!json.Valid(raw){return nil,errors.New("invalid reviewed provider JSON")}
 return map[string]any{"statusCode":resp.StatusCode,"body":string(raw)},nil
}
