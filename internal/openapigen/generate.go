// Package openapigen imports a deliberately bounded OpenAPI JSON subset.
// No network, filesystem reference resolution or executable registration.
package openapigen

import (
 "bytes"
 "encoding/json"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "io"
 "net/url"
 "regexp"
 "sort"
 "strings"
 "unicode/utf8"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/outbound"
 "github.com/vaibhav/pul/internal/pack"
)

const MaxInput=4<<20
const MaxOperations=256
var providerName=regexp.MustCompile("^[a-z][a-z0-9_]{0,39}$")
var operationName=regexp.MustCompile("^[A-Za-z][A-Za-z0-9_]{0,59}$")
var paramName=regexp.MustCompile("^[A-Za-z][A-Za-z0-9_-]{0,63}$")
var pathPart=regexp.MustCompile("^[A-Za-z0-9_~-][A-Za-z0-9_.~-]*$")
var templatePart=regexp.MustCompile("^\\{([A-Za-z][A-Za-z0-9_-]{0,63})\\}$")
var version=regexp.MustCompile("^3\\.(0|1)\\.[0-9]{1,3}$")
var bad=errors.New("unsupported or unsafe OpenAPI document")
type object=map[string]any

// Decode rejects duplicate keys, all reference indirection, excessively
// nested documents and trailing values before building any manifest.
func decode(raw []byte)(object,error){
 if len(raw)==0||len(raw)>MaxInput||!utf8.Valid(raw){return nil,bad}
 d:=json.NewDecoder(bytes.NewReader(raw));d.UseNumber();nodes:=0
 v,e:=readValue(d,0,&nodes);if e!=nil{return nil,bad}
 if _,e=d.Token();e!=io.EOF{return nil,bad}
 m,ok:=v.(object);if !ok{return nil,bad};return m,nil
}
func readValue(d *json.Decoder,depth int,nodes *int)(any,error){
 *nodes++
 if depth>24||*nodes>100000{return nil,bad}
 tok,e:=d.Token();if e!=nil{return nil,bad}
 switch tok{
 case json.Delim('{'):
  m:=object{};for d.More(){k,e:=d.Token();if e!=nil{return nil,bad};key,ok:=k.(string);if !ok||len(key)>256||key=="$dynamicRef"||key=="$recursiveRef"{return nil,bad};if _,ok=m[key];ok{return nil,bad};v,e:=readValue(d,depth+1,nodes);if e!=nil{return nil,bad};m[key]=v};end,e:=d.Token();if e!=nil||end!=json.Delim('}'){return nil,bad};return m,nil
 case json.Delim('['):
  a:=[]any{};for d.More(){v,e:=readValue(d,depth+1,nodes);if e!=nil{return nil,bad};a=append(a,v)};end,e:=d.Token();if e!=nil||end!=json.Delim(']'){return nil,bad};return a,nil
 default:return tok,nil
 }
}
func text(v any)string{s,_:=v.(string);return s}
func keys(m object)[]string{out:=make([]string,0,len(m));for k:=range m{out=append(out,k)};sort.Strings(out);return out}
func only(m object,allowed ...string)bool{for k:=range m{found:=false;for _,a:=range allowed{if k==a{found=true;break}};if !found{return false}};return true}

func safePath(p string,templates bool)(map[string]bool,error){
 if len(p)==0||len(p)>1024||p[0]!='/'||strings.Contains(p,"//"){return nil,bad}
 vars:=map[string]bool{}
 if p=="/"{return vars,nil}
 for _,part:=range strings.Split(p[1:],"/"){
  if match:=templatePart.FindStringSubmatch(part);templates&&len(match)==2{if vars[match[1]]{return nil,bad};vars[match[1]]=true;continue}
  if !pathPart.MatchString(part)||part=="."||part==".."{return nil,bad}
 }
 return vars,nil
}
func fixedServer(root object)(string,string,error){
 servers,ok:=root["servers"].([]any);if !ok||len(servers)!=1{return "","",bad}
 srv,ok:=servers[0].(object);if !ok||!only(srv,"url","description"){return "","",bad}
 raw:=text(srv["url"]);host,e:=outbound.Host(raw);if e!=nil{return "","",bad}
 u,e:=url.Parse(raw);if e!=nil||u.RawQuery!=""||u.ForceQuery||u.RawPath!=""||strings.Contains(raw,"%"){return "","",bad}
 if u.Path!=""{if _,e:=safePath(u.Path,false);e!=nil{return "","",bad}}
 return strings.TrimRight(raw,"/"),host,nil
}

// schema is a small structural subset, not a general JSON Schema engine.
// Copy only validated structural fields; omit descriptions/examples/defaults.
func schema(raw any,depth int)(object,error){
 m,ok:=raw.(object);if !ok||depth>8{return nil,bad}
 if !only(m,"type","properties","required","items","description","title","example","examples","default","additionalProperties","enum","minLength","maxLength"){return nil,bad}
 typ:=text(m["type"]);out:=object{"type":typ}
 if typ!="string"{for _,k:=range []string{"enum","minLength","maxLength"}{if _,ok:=m[k];ok{return nil,bad}}}
 switch typ{
 case "string","integer","number","boolean":
  for _,k:=range []string{"properties","required","items","additionalProperties"}{if _,ok:=m[k];ok{return nil,bad}}
  if typ=="string"{
   low,high:=int64(0),int64(65536)
   for _,key:=range []string{"minLength","maxLength"}{
    if raw,ok:=m[key];ok{n,ok:=raw.(json.Number);if !ok{return nil,bad};value,e:=n.Int64();if e!=nil||value<0||value>65536{return nil,bad};out[key]=value;if key=="minLength"{low=value}else{high=value}}
   }
   if low>high{return nil,bad}
   if raw,ok:=m["enum"];ok{
    a,ok:=raw.([]any);if !ok||len(a)==0||len(a)>128{return nil,bad}
    values:=[]any{};seen:=map[string]bool{}
    for _,v:=range a{str,ok:=v.(string);if !ok||!utf8.ValidString(str)||strings.ContainsRune(str,0)||len(str)>65536||seen[str]{return nil,bad};seen[str]=true;values=append(values,str)}
    out["enum"]=values
   }
  }
 case "array":
  if !only(m,"type","items","description","title","example","examples","default"){return nil,bad}
  item,e:=schema(m["items"],depth+1);if e!=nil{return nil,e};out["items"]=item;out["maxItems"]=100
 case "object":
  if _,ok:=m["items"];ok{return nil,bad}
  if v,ok:=m["additionalProperties"];ok&&v!=false{return nil,bad}
  p:=object{};if raw,ok:=m["properties"];ok{var good bool;p,good=raw.(object);if !good||len(p)>64{return nil,bad}}
  props:=object{};for _,k:=range keys(p){if !paramName.MatchString(k){return nil,bad};v,e:=schema(p[k],depth+1);if e!=nil{return nil,e};props[k]=v}
  required:=[]string{};seen:=map[string]bool{}
  if raw,ok:=m["required"];ok{a,ok:=raw.([]any);if !ok{return nil,bad};for _,v:=range a{k:=text(v);if _,ok:=props[k];!ok||seen[k]{return nil,bad};seen[k]=true;required=append(required,k)}}
  sort.Strings(required);out["properties"]=props;out["required"]=required;out["additionalProperties"]=false
 default:return nil,bad
 }
 return out,nil
}
type parameter struct{location,name string;required bool;schema object}
func parameters(raw any,stripe bool)(map[string]parameter,error){
 out:=map[string]parameter{};if raw==nil{return out,nil}
 a,ok:=raw.([]any);if !ok||len(a)>64{return nil,bad}
 for _,v:=range a{
  m,ok:=v.(object);if !ok||!only(m,"name","in","required","schema","description","example","examples","deprecated","style","explode"){return nil,bad}
  name,location:=text(m["name"]),text(m["in"]);if !paramName.MatchString(name)||location!="path"&&location!="query"{return nil,bad}
  required:=false;if v,ok:=m["required"];ok{var good bool;required,good=v.(bool);if !good{return nil,bad}}
  if location=="path"&&!required{return nil,bad}
  sc,e:=schema(m["schema"],0);if e!=nil||sc["type"]=="object"{return nil,bad}
  style:="";if raw,ok:=m["style"];ok{var good bool;style,good=raw.(string);if !good||style==""{return nil,bad}}
  explode:=false;if raw,ok:=m["explode"];ok{var good bool;explode,good=raw.(bool);if !good{return nil,bad}}
  if sc["type"]=="array"{
   // Stripe documents expand[]=value; never infer a generic deepObject array encoding.
   item,ok:=sc["items"].(object);if !stripe||location!="query"||name!="expand"||style!="deepObject"||!explode||!ok||item["type"]!="string"{return nil,bad}
   sc["pulQueryEncoding"]="bracket-array"
  }else if style!=""&&(location=="path"&&style!="simple"||location=="query"&&style!="form"){return nil,bad}
  k:=location+":"+name;if _,ok:=out[k];ok{return nil,bad};out[k]=parameter{location,name,required,sc}
 }
 return out,nil
}
func inputs(shared map[string]parameter,op object,vars map[string]bool,stripe bool)(object,[]string,error){
 params:=map[string]parameter{};for k,p:=range shared{params[k]=p}
 local,e:=parameters(op["parameters"],stripe);if e!=nil{return nil,nil,e};for k,p:=range local{params[k]=p}
 props:=object{};required:=[]string{}
 for _,location:=range []string{"path","query"}{
  fields:=object{};req:=[]string{}
  for _,p:=range params{if p.location!=location{continue};if location=="path"&&!vars[p.name]{return nil,nil,bad};fields[p.name]=p.schema;if p.required{req=append(req,p.name)}}
  if location=="path"&&len(fields)!=len(vars){return nil,nil,bad}
  if len(fields)>0{sort.Strings(req);props[location]=object{"type":"object","properties":fields,"required":req,"additionalProperties":false};if len(req)>0{required=append(required,location)}}
 }
 if raw,ok:=op["requestBody"];ok{
  body,ok:=raw.(object);if !ok||!only(body,"required","content","description"){return nil,nil,bad}
  content,ok:=body["content"].(object);if !ok||len(content)!=1{return nil,nil,bad}
  media,ok:=content["application/json"].(object)
  form:=false;if !ok{media,ok=content["application/x-www-form-urlencoded"].(object);form=ok}
  if !ok||!only(media,"schema","example","examples","encoding"){return nil,nil,bad}
  if raw,ok:=media["encoding"];ok{encoding,ok:=raw.(object);if !form||!ok||len(encoding)!=0{return nil,nil,bad}}
  sc,e:=schema(media["schema"],0);if e!=nil{return nil,nil,e}
  if form{
   if sc["type"]!="object"{return nil,nil,bad}
   fields,ok:=sc["properties"].(object);if !ok{return nil,nil,bad}
   for _,raw:=range fields{field,ok:=raw.(object);if !ok{return nil,nil,bad};switch field["type"]{case "string","integer","number","boolean":default:return nil,nil,bad}}
  }
  requiredBody:=false
  if v,ok:=body["required"];ok{b,ok:=v.(bool);if !ok{return nil,nil,bad};requiredBody=b}
  fields,_:=sc["properties"].(object)
  // Stripe includes optional, strictly empty form bodies even for GET.
  // No caller-supplied body is allowed in this case.
  if !(stripe&&form&&!requiredBody&&sc["type"]=="object"&&len(fields)==0){
   props["body"]=sc;if requiredBody{required=append(required,"body")}
  }
 }
 sort.Strings(required);return object{"type":"object","properties":props,"required":required,"additionalProperties":false},required,nil
}

// Generate produces an L0-only pack; even GET requires explicit review.
// Operation IDs are normalized deterministically and collisions rejected.
func Generate(raw []byte,provider string)(pack.Manifest,error){
 empty:=pack.Manifest{}
 if !providerName.MatchString(provider){return empty,bad}
 root,e:=decodeSpecification(raw);if e!=nil||!version.MatchString(text(root["openapi"])){return empty,bad}
 if _,ok:=root["webhooks"];ok{return empty,bad}
 server,host,e:=fixedServer(root);if e!=nil{return empty,e}
 stripe:=provider=="stripe"&&server=="https://api.stripe.com"
 paths,ok:=root["paths"].(object);if !ok||len(paths)==0||len(paths)>MaxOperations{return empty,bad}
 m:=pack.Manifest{SchemaVersion:"pul.integration-pack/v1",Provider:provider,DisplayName:provider,Version:sourceDigest(raw),Maturity:pack.MaturityCatalogImported,Operations:[]pack.OperationSpec{}}
 seen:=map[string]bool{}
 for _,p:=range keys(paths){
  vars,e:=safePath(p,true);if e!=nil{return empty,e}
  item,ok:=paths[p].(object);if !ok{return empty,bad}
  if !only(item,"parameters","summary","description","get","post","put","patch","delete","head","options"){return empty,bad}
  shared,e:=parameters(item["parameters"],stripe);if e!=nil{return empty,e}
  for _,method:=range []string{"get","post","put","patch","delete","head","options"}{
   raw,ok:=item[method];if !ok{continue}
   op,ok:=raw.(object);if !ok||!only(op,"operationId","summary","description","parameters","requestBody","responses","security","tags","deprecated","externalDocs"){return empty,bad}
   id:=text(op["operationId"]);if !operationName.MatchString(id){return empty,bad}
   verb:=strings.ToLower(id);name:="api."+provider+"."+verb
   if seen[name]||len(m.Operations)>=MaxOperations{return empty,bad};seen[name]=true
   if _,ok:=op["responses"].(object);!ok{return empty,bad}
   input,required,e:=inputs(shared,op,vars,stripe);if e!=nil{return empty,e}
   risk:=model.RiskExternalWrite;if method=="get"||method=="head"||method=="options"{risk=model.RiskRead};if method=="delete"{risk=model.RiskDestructive}
   // No imported text, security scheme, credential or maturity assertion
   // can authorize execution. Security metadata remains review-required.
   def:=model.Operation{Name:name,Domain:"api",Provider:provider,Verb:verb,Risk:risk,ApprovalDefault:model.ApprovalRequired,Description:"Imported OpenAPI operation; review required",InputSchema:input,RequiredInput:required,Maturity:pack.MaturityCatalogImported,ExecutionMode:"catalog_only",Retry:"never",AllowedHosts:[]string{host}}
   contentType:="";if body,ok:=op["requestBody"].(object);ok{if content,ok:=body["content"].(object);ok{if _,ok:=content["application/x-www-form-urlencoded"];ok{contentType="application/x-www-form-urlencoded"}}}
   m.Operations=append(m.Operations,pack.OperationSpec{Operation:def,Maturity:pack.MaturityCatalogImported,Protocol:"rest",Rest:&pack.RestSpec{Method:strings.ToUpper(method),ServerURL:server,Path:p,ContentType:contentType},Source:"openapi-local-json"})
  }
 }
 if len(m.Operations)==0||len(pack.Validate(m))!=0{return empty,bad}
 encoded,e:=json.Marshal(m);if e!=nil||len(encoded)>MaxInput{return empty,bad}
 sort.Slice(m.Operations,func(i,j int)bool{return m.Operations[i].Operation.Name<m.Operations[j].Operation.Name})
 return m,nil
}

func sourceDigest(raw []byte)string{sum:=sha256.Sum256(raw);return "sha256:"+hex.EncodeToString(sum[:])}
