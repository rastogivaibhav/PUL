package openapigen

import(
 "bytes"
 "context"
 "encoding/json"
 "encoding/base64"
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
 root,e:=decodeSpecification(raw);if e!=nil||!bearerCompatible(root){return nil,reviewError}
 p:=&Reviewed{provider:provider,digest:expected}
 for _,spec:=range m.Operations{
  // Conservative initial execution subset. No GET body, no ambiguous
  // generated tool name, no automatic auth scheme interpretation.
  if len(spec.Operation.Name)>100||len(strings.NewReplacer("_","_u",".","_d","-","_h").Replace(spec.Operation.Name))+7>128{return nil,reviewError}
  props,_:=spec.Operation.InputSchema["properties"].(map[string]any)
  for _,location:=range []string{"path","query"}{group,_:=props[location].(map[string]any);fields,_:=group["properties"].(map[string]any);for key:=range fields{if credentialParam(key){return nil,reviewError}}}
  if _,ok:=props["body"];ok&&(spec.Rest.Method=="GET"||spec.Rest.Method=="HEAD"||spec.Rest.Method=="OPTIONS"){return nil,reviewError}
  if spec.Rest.ContentType=="application/x-www-form-urlencoded"{body,_:=props["body"].(object);fields,_:=body["properties"].(object);for key:=range fields{if credentialParam(key){return nil,reviewError}}}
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
 q:=url.Values{};if params,ok:=req.Input["query"].(map[string]any);ok{for k,v:=range params{
  if a,ok:=v.([]any);ok{
   if p.provider!="stripe"||selected.Rest.ServerURL!="https://api.stripe.com"||k!="expand"{return nil,reviewError}
   for _,x:=range a{value,ok:=connector.ReviewedScalar(x);if !ok{return nil,reviewError};q.Add(k+"[]",value)}
  }else{value,ok:=connector.ReviewedScalar(v);if !ok{return nil,reviewError};q.Set(k,value)}
 }};u.RawQuery=q.Encode()
 if len(u.String())>8192||outbound.Allowed(u.String(),selected.Operation.AllowedHosts)!=nil{return nil,reviewError}
 var body io.Reader
 contentType:="application/json"
 if v,ok:=req.Input["body"];ok{
  var raw []byte
  switch selected.Rest.ContentType{
  case "":
   raw,e=json.Marshal(v);if e!=nil{return nil,reviewError}
  case "application/x-www-form-urlencoded":
   fields,ok:=v.(map[string]any);if !ok{return nil,reviewError};form:=url.Values{}
   for k,x:=range fields{if credentialParam(k){return nil,reviewError};value,ok:=connector.ReviewedScalar(x);if !ok{return nil,reviewError};form.Set(k,value)}
   raw=[]byte(form.Encode());contentType=selected.Rest.ContentType
  default:return nil,reviewError
  }
  if len(raw)>outbound.MaxRequestBytes{return nil,reviewError};body=bytes.NewReader(raw)
 }
 httpReq,e:=http.NewRequestWithContext(ctx,selected.Rest.Method,u.String(),body);if e!=nil{return nil,reviewError}
 httpReq.Header.Set("Authorization","Bearer "+p.token);httpReq.Header.Set("Accept","application/json");if body!=nil{httpReq.Header.Set("Content-Type",contentType)}
 client:=p.client;if client==nil{client=outbound.Client(20*time.Second,selected.Operation.AllowedHosts...)}
 resp,e:=client.Do(httpReq);if e!=nil{return nil,errors.New("reviewed provider request failed")};defer resp.Body.Close()
 raw,e:=outbound.ReadBounded(resp.Body,64<<10);if e!=nil{return nil,e}
 if resp.StatusCode<200||resp.StatusCode>=300{return nil,connector.HTTPError("reviewed",resp.StatusCode)}
 if resp.StatusCode!=204&&selected.Rest.Method!="HEAD"&&!json.Valid(raw){return nil,errors.New("invalid reviewed provider JSON")}
 if !safeProviderBody(raw,p.token){return nil,errors.New("reviewed provider response withheld")}
 return map[string]any{"statusCode":resp.StatusCode,"body":string(raw)},nil
}

func credentialParam(key string)bool{
 switch strings.NewReplacer("_","","-","",".","").Replace(strings.ToLower(key)){
 case "authorization","proxyauthorization","token","accesstoken","refreshtoken","apikey","clientsecret","password","secret","credential","bearertoken","cookie","sessiontoken":return true
 }
 return false
}
func bearerCompatible(root object)bool{
 components,_:=root["components"].(object);schemes,_:=components["securitySchemes"].(object)
 check:=func(raw any)bool{
  a,ok:=raw.([]any);if !ok||len(a)!=1{return false}
  requirement,ok:=a[0].(object);if !ok||len(requirement)!=1{return false}
  for name,v:=range requirement{
   scopes,ok:=v.([]any);if !ok||len(scopes)!=0{return false}
   scheme,ok:=schemes[name].(object);if !ok||!only(scheme,"type","scheme","bearerFormat","description")||scheme["type"]!="http"||scheme["scheme"]!="bearer"{return false}
  };return true
 }
 if v,ok:=root["security"];ok&&!check(v){return false}
 paths,_:=root["paths"].(object)
 for _,item:=range paths{p,_:=item.(object);for _,method:=range []string{"get","post","put","patch","delete","head","options"}{op,_:=p[method].(object);if v,ok:=op["security"];ok&&!check(v){return false}}}
 return true
}
func safeProviderBody(raw []byte,token string)bool{
 if len(raw)==0{return true}
 variants:=[]string{token,url.QueryEscape(token),base64.StdEncoding.EncodeToString([]byte(token)),base64.RawStdEncoding.EncodeToString([]byte(token)),base64.RawURLEncoding.EncodeToString([]byte(token))}
 safe:=func(s string)bool{for _,v:=range variants{if strings.Contains(s,v){return false}};return true}
 if !safe(string(raw)){return false}
 d:=json.NewDecoder(bytes.NewReader(raw));d.UseNumber();count:=0
 var walk func(int)bool
 walk=func(depth int)bool{
  count++;if depth>32||count>20000{return false}
  tok,e:=d.Token();if e!=nil{return false}
  switch x:=tok.(type){
  case string:return safe(x)
  case json.Number:return safe(string(x))
  case json.Delim:
   switch x{
   case '{':
    keys:=map[string]bool{}
    for d.More(){key,e:=d.Token();k,ok:=key.(string);if e!=nil||!ok||keys[k]||!safe(k){return false};keys[k]=true;if !walk(depth+1){return false}}
    last,e:=d.Token();return e==nil&&last==json.Delim('}')
   case '[':
    for d.More(){if !walk(depth+1){return false}};last,e:=d.Token();return e==nil&&last==json.Delim(']')
   default:return false
   }
  default:return true
  }
 }
 if !walk(0){return false};_,e:=d.Token();return e==io.EOF
}
