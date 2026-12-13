package openapigen

import (
 "bytes"
 "encoding/json"
 "io"
 "regexp"
 "strings"
 "unicode/utf8"

 "go.yaml.in/yaml/v3"
)
var componentName=regexp.MustCompile("^[A-Za-z0-9_.-]{1,128}$")
var decimalNumber=regexp.MustCompile("^-?(0|[1-9][0-9]*)(\\.[0-9]+)?([eE][+-]?[0-9]+)?$")

func decodeSpecification(raw []byte)(object,error){
 if len(raw)==0||len(raw)>MaxInput||!utf8.Valid(raw){return nil,bad}
 trimmed:=bytes.TrimSpace(raw);if len(trimmed)==0{return nil,bad}
 var root object
 var e error
 if trimmed[0]=='{'||trimmed[0]=='['{root,e=decode(raw)}else{
  d:=yaml.NewDecoder(bytes.NewReader(raw));var n yaml.Node
  if d.Decode(&n)!=nil||d.Decode(new(yaml.Node))!=io.EOF||n.Kind!=yaml.DocumentNode||len(n.Content)!=1{return nil,bad}
  count:=0;v,err:=yamlValue(n.Content[0],0,&count);if err!=nil{return nil,bad}
  b,err:=json.Marshal(v);if err!=nil||len(b)>MaxInput{return nil,bad};root,e=decode(b)
 }
 if e!=nil{return nil,bad}
 count,budget:=0,MaxInput;v,e:=expand(root,root,map[string]bool{},0,&count,&budget);if e!=nil{return nil,bad}
 m,ok:=v.(object);if !ok{return nil,bad};encoded,e:=json.Marshal(m);if e!=nil||len(encoded)>MaxInput{return nil,bad};return m,nil
}
func yamlValue(n *yaml.Node,depth int,count *int)(any,error){
 *count++;if depth>24||*count>100000||n.Anchor!=""||n.Kind==yaml.AliasNode||n.Style&yaml.TaggedStyle!=0{return nil,bad}
 switch n.Kind{
 case yaml.MappingNode:
  if n.Tag!="!!map"||len(n.Content)%2!=0{return nil,bad};m:=object{}
  for i:=0;i<len(n.Content);i+=2{
   k:=n.Content[i];if k.Kind!=yaml.ScalarNode||k.Tag!="!!str"||k.Anchor!=""||k.Style&yaml.TaggedStyle!=0||k.Value=="<<"||len(k.Value)>256{return nil,bad}
   if _,ok:=m[k.Value];ok{return nil,bad};v,e:=yamlValue(n.Content[i+1],depth+1,count);if e!=nil{return nil,bad};m[k.Value]=v
  };return m,nil
 case yaml.SequenceNode:
  if n.Tag!="!!seq"{return nil,bad};a:=[]any{};for _,item:=range n.Content{v,e:=yamlValue(item,depth+1,count);if e!=nil{return nil,bad};a=append(a,v)};return a,nil
 case yaml.ScalarNode:
  switch n.Tag{
  case "!!str":return n.Value,nil
  case "!!null":if n.Value=="null"||n.Value==""{return nil,nil}
  case "!!bool":if n.Value=="true"{return true,nil};if n.Value=="false"{return false,nil}
  case "!!int","!!float":if decimalNumber.MatchString(n.Value){return json.Number(n.Value),nil}
  }
 }
 return nil,bad
}
// Only exact document-local components are resolved. Never open a file or
// URL. Bound both expansion depth and total nodes; reject cycles and siblings.
func expand(root object,v any,stack map[string]bool,depth int,count,budget *int)(any,error){
 *count++;*budget-=8;if depth>24||*count>100000||*budget<0{return nil,bad}
 switch x:=v.(type){
 case object:
  if ref,ok:=x["$ref"];ok{
   if len(x)!=1{return nil,bad};s,ok:=ref.(string);if !ok||stack[s]{return nil,bad}
   parts:=strings.Split(s,"/");if len(parts)!=4||parts[0]!="#"||parts[1]!="components"||!componentName.MatchString(parts[3]){return nil,bad}
   switch parts[2]{case "schemas","parameters","requestBodies","responses":default:return nil,bad}
   comp,ok:=root["components"].(object);if !ok{return nil,bad};group,ok:=comp[parts[2]].(object);if !ok{return nil,bad};target,ok:=group[parts[3]];if !ok{return nil,bad}
   stack[s]=true;out,e:=expand(root,target,stack,depth+1,count,budget);delete(stack,s);return out,e
  }
  out:=object{};for k,item:=range x{*budget-=len(k)*6;if *budget<0{return nil,bad};if k=="$dynamicRef"||k=="$recursiveRef"{return nil,bad};v,e:=expand(root,item,stack,depth+1,count,budget);if e!=nil{return nil,bad};out[k]=v};return out,nil
 case []any:
  out:=[]any{};for _,item:=range x{v,e:=expand(root,item,stack,depth+1,count,budget);if e!=nil{return nil,bad};out=append(out,v)};return out,nil
 case string:*budget-=len(x)*6;if *budget<0{return nil,bad};return x,nil
 case json.Number:*budget-=len(x);if *budget<0{return nil,bad};return x,nil
 default:return v,nil
 }
}
