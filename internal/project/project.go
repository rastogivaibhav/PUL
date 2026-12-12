// Package project implements the deliberately small version-one project format.
package project

import (
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "regexp"
 "strings"

 "go.yaml.in/yaml/v3"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/policy"
)

const MaxBytes=64<<10
var identifier=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$")
var bindingID=regexp.MustCompile("^[a-z][a-z0-9_]*:[a-z][a-z0-9_-]{0,63}$")

type Rule struct{
 Operation string `json:"operation" yaml:"operation"`
 Connection string `json:"connection" yaml:"connection"`
 Resources map[string]string `json:"resources,omitempty" yaml:"resources,omitempty"`
}
type Profile struct{
 Allow []Rule `json:"allow,omitempty" yaml:"allow,omitempty"`
 Deny []Rule `json:"deny,omitempty" yaml:"deny,omitempty"`
 Approval []Rule `json:"approval,omitempty" yaml:"approval,omitempty"`
}
type Project struct{
 Version int `json:"version" yaml:"version"`
 Project string `json:"project" yaml:"project"`
 Connections map[string]string `json:"connections" yaml:"connections"`
 Profiles map[string]Profile `json:"profiles" yaml:"profiles"`
}

func Parse(raw []byte)(Project,error){
 var out Project
 if len(raw)==0||len(raw)>MaxBytes{return out,errors.New("invalid project size")}
 dec:=yaml.NewDecoder(bytes.NewReader(raw));var doc yaml.Node
 if err:=dec.Decode(&doc);err!=nil{return out,errors.New("invalid YAML")}
 var extra yaml.Node;if err:=dec.Decode(&extra);err!=io.EOF{return out,errors.New("exactly one YAML document required")}
 if doc.Kind!=yaml.DocumentNode||len(doc.Content)!=1{return out,errors.New("invalid project root")}
 count:=0;v,err:=value(doc.Content[0],0,&count);if err!=nil{return out,err}
 root,ok:=v.(map[string]any);if !ok||!keys(root,"version","project","connections","profiles")||len(root)!=4{return out,errors.New("invalid project keys")}
 version,ok:=root["version"].(int);if !ok||version!=1{return out,errors.New("unsupported project version")}
 name,ok:=root["project"].(string);if !ok||!identifier.MatchString(name){return out,errors.New("invalid project name")}
 aliases,ok:=root["connections"].(map[string]any);if !ok||len(aliases)>64{return out,errors.New("invalid connections")}
 for alias,hint:=range aliases{s,ok:=hint.(string);if !identifier.MatchString(alias)||!ok||!bindingID.MatchString(s){return out,errors.New("invalid connection alias")}}
 profiles,ok:=root["profiles"].(map[string]any);if !ok||len(profiles)==0||len(profiles)>64{return out,errors.New("invalid profiles")}
 total:=0
 for id,v:=range profiles{
  fields,ok:=v.(map[string]any);if !identifier.MatchString(id)||!ok||!keys(fields,"allow","deny","approval"){return out,errors.New("invalid profile")}
  for _,raw:=range fields{
   rules,ok:=raw.([]any);if !ok{return out,errors.New("invalid rules")}
   total+=len(rules);if total>256{return out,errors.New("too many rules")}
   for _,v:=range rules{
    rule,ok:=v.(map[string]any);if !ok||!keys(rule,"operation","connection","resources"){return out,errors.New("invalid rule keys")}
    operation,ok:=rule["operation"].(string);if !ok||operation==""||len(operation)>256{return out,errors.New("invalid operation")}
    alias,ok:=rule["connection"].(string);if !ok||aliases[alias]==nil{return out,errors.New("unresolved alias")}
    if raw,ok:=rule["resources"];ok{resources,ok:=raw.(map[string]any);if !ok||len(resources)>8{return out,errors.New("invalid resources")};for k,v:=range resources{s,ok:=v.(string);if !ok||k==""||len(k)>64||s==""||len(s)>256{return out,errors.New("invalid resource")}}}
   }
  }
 }
 normalized,_:=json.Marshal(root);if json.Unmarshal(normalized,&out)!=nil{return Project{},errors.New("invalid project structure")};return out,nil
}
func keys(m map[string]any,allowed ...string)bool{
 for key:=range m{ok:=false;for _,a:=range allowed{if key==a{ok=true;break}};if !ok{return false}};return true
}
// Reject aliases, anchors, merge keys, custom tags, non-string keys,
// duplicate keys, coercions other than version integer, and deep structures.
func value(n *yaml.Node,depth int,count *int)(any,error){
 *count=*count+1
 if depth>12||*count>4096||n.Anchor!=""||n.Kind==yaml.AliasNode||n.Style&yaml.TaggedStyle!=0{return nil,errors.New("unsupported YAML structure")}
 switch n.Kind{
 case yaml.MappingNode:
  if n.Tag!="!!map"||len(n.Content)%2!=0{return nil,errors.New("invalid mapping")}
  out:=map[string]any{}
  for i:=0;i<len(n.Content);i+=2{
   key,err:=value(n.Content[i],depth+1,count);if err!=nil{return nil,err};k,ok:=key.(string);if !ok||k=="<<"{return nil,errors.New("invalid mapping key")}
   if _,exists:=out[k];exists{return nil,errors.New("duplicate mapping key")}
   v,err:=value(n.Content[i+1],depth+1,count);if err!=nil{return nil,err};out[k]=v
  };return out,nil
 case yaml.SequenceNode:
  if n.Tag!="!!seq"{return nil,errors.New("invalid sequence")}
  out:=[]any{};for _,child:=range n.Content{v,err:=value(child,depth+1,count);if err!=nil{return nil,err};out=append(out,v)};return out,nil
 case yaml.ScalarNode:
  switch n.Tag{case "!!str":if len(n.Value)>256||strings.ContainsAny(n.Value,"\x00\r\n"){return nil,errors.New("invalid scalar")};return n.Value,nil;case "!!int":if n.Value=="1"{return 1,nil}}
 }
 return nil,errors.New("unsupported YAML value")
}
type profileEntry struct{effect string;rule Rule}
func profileRules(p Profile)[]profileEntry{
 out:=[]profileEntry{}
 for _,g:=range []struct{effect string;rules []Rule}{{"allow",p.Allow},{"deny",p.Deny},{"approval",p.Approval}}{for _,r:=range g.rules{out=append(out,profileEntry{g.effect,r})}}
 return out
}
func provider(id string)string{p,_,_:=strings.Cut(id,":");return p}
func Validate(p Project,ops []model.Operation)error{
 known:=map[string]model.Operation{};for _,op:=range ops{known[op.Name]=op}
 for _,profile:=range p.Profiles{
  rules:=[]model.PolicyRule{}
  for _,entry:=range profileRules(profile){
   r:=entry.rule;op,ok:=known[r.Operation];hint:=p.Connections[r.Connection]
   if !ok||op.ExecutionMode!="native"||op.Version==""||provider(hint)!=op.Provider{return errors.New("unknown, non-native or mismatched operation")}
   rules=append(rules,model.PolicyRule{Effect:entry.effect,Operation:r.Operation,Connection:hint,Environment:"local",Resources:r.Resources})
  }
  if err:=policy.ValidateRules(rules,ops);err!=nil{return err}
 }
 return nil
}
func Marshal(p Project)([]byte,error){return yaml.Marshal(p)}
