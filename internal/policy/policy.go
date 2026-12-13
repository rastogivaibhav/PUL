package policy

import (
 "bytes"
 "encoding/json"
 "fmt"
 "regexp"
 "slices"
 "strings"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/connector"
)

var ownerPattern=regexp.MustCompile("^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$")
var repoPattern=regexp.MustCompile("^[A-Za-z0-9_.-]{1,100}$")
var channelPattern=regexp.MustCompile("^[CGD][A-Z0-9]{2,63}$")
var messagePattern=regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")
var numberPattern=regexp.MustCompile("^[1-9][0-9]{0,14}$")
var connectionPattern=regexp.MustCompile("^[a-z][a-z0-9_]*:[a-z][a-z0-9_-]{0,63}$")
var envPattern=regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$")

func repository(owner,repo string)(string,bool){
 if !ownerPattern.MatchString(owner)||!repoPattern.MatchString(repo)||repo=="."||repo==".."||strings.HasSuffix(strings.ToLower(repo),".git"){return "",false}
 return strings.ToLower(owner+"/"+repo),true
}
func resourceKind(op string)string{
 switch op{case "repo.github.create_issue","repo.github.comment_issue":return "repository";case "chat.slack.post_message":return "channel";case "email.gmail.read":return "message";default:return ""}
}
func canonicalResource(kind,value string)(string,bool){
 if strings.HasPrefix(kind,"path."){return connector.ReviewedPathValue(value)}
 switch kind{
 case "repository":owner,repo,ok:=strings.Cut(value,"/");if !ok{return "",false};return repository(owner,repo)
 case "channel":return value,channelPattern.MatchString(value)
 case "message":return value,messagePattern.MatchString(value)
 default:return "",false
 }
}
func extract(op model.Operation,input map[string]any)(map[string]string,bool){
 if op.ReviewDigest!=""{
  values:=map[string]string{};props:=reviewPathProps(op)
  if len(props)==0{return values,true}
  path,ok:=input["path"].(map[string]any);if !ok||len(path)!=len(props){return nil,false}
  for key:=range props{v,ok:=connector.ReviewedPathValue(path[key]);if !ok{return nil,false};values["path."+key]=v};return values,true
 }
 kind:=resourceKind(op.Name)
 get:=func(k string)string{v,_:=input[k].(string);return v}
 switch kind{
 case "repository":
  if op.Provider!="github"{return nil,false}
  v,ok:=repository(get("owner"),get("repo"));if !ok{return nil,false}
  if op.Name=="repo.github.comment_issue"{
   var n string
   switch x:=input["issue_number"].(type){case string:n=x;case float64:n=fmt.Sprintf("%.0f",x);if x!=float64(int64(x)){return nil,false};case int:n=fmt.Sprint(x);default:return nil,false}
   if !numberPattern.MatchString(n){return nil,false}
  }
  return map[string]string{kind:v},true
 case "channel":if op.Provider!="slack"{return nil,false};v,ok:=canonicalResource(kind,get("channel"));return map[string]string{kind:v},ok
 case "message":if op.Provider!="gmail"{return nil,false};v,ok:=canonicalResource(kind,get("message_id"));return map[string]string{kind:v},ok
 default:return nil,true
 }
}
// Strictly decode a replacement rule set; unknown fields must not disappear.
func DecodeRules(raw []byte)([]model.PolicyRule,error){
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 var rules []model.PolicyRule
 if err:=d.Decode(&rules);err!=nil{return nil,err}
 if rules==nil{return nil,fmt.Errorf("policy rules must be an array")}
 if d.More(){return nil,fmt.Errorf("trailing policy data")}
 return rules,nil
}
func ValidateRules(rules []model.PolicyRule,ops []model.Operation)error{
 if len(rules)>256{return fmt.Errorf("too many policy rules")}
 known:=map[string]model.Operation{};for _,op:=range ops{known[op.Name]=op}
 for _,r:=range rules{
  if r.Effect!="allow"&&r.Effect!="deny"&&r.Effect!="approval"{return fmt.Errorf("unknown policy effect")}
  op,ok:=known[r.Operation];if !ok{return fmt.Errorf("unknown operation")}
  if r.Connection!=""&&(!connectionPattern.MatchString(r.Connection)||!strings.HasPrefix(r.Connection,op.Provider+":")){return fmt.Errorf("invalid connection constraint")}
  if r.Environment!=""&&!envPattern.MatchString(r.Environment){return fmt.Errorf("invalid environment constraint")}
  for k,v:=range r.Resources{if !supportedResource(op,k){return fmt.Errorf("unsupported resource constraint")};if _,ok:=canonicalResource(k,v);!ok{return fmt.Errorf("invalid resource constraint")}}
 }
 return nil
}
func denied(reason string)model.PolicyDecision{return model.PolicyDecision{Decision:"deny",Reason:reason}}
func Version(app model.App)string{return model.Digest([]any{"pul-policy-v1",app.ID,app.Environment,app.Status,app.TokenHash,app.PolicyRevision,app.AllowedOperations,app.DeniedOperations,app.ApprovalRequired,app.PolicyRules,app.ConnectorLocks})}
func Evaluate(app model.App,op model.Operation)model.PolicyDecision{return EvaluateRequest(app,op,model.ExecutionRequest{},[]model.Operation{op})}
func EvaluateRequest(app model.App,op model.Operation,req model.ExecutionRequest,ops []model.Operation)model.PolicyDecision{
 if app.Status!="active"{return denied("app inactive")}
 if app.ConnectorLocks!=nil{if digest,ok:=app.ConnectorLocks[op.Name];!ok||digest!=model.Digest(op){return denied("connector contract lock mismatch; operator must re-plan")}}
 if req.Environment!=""&&req.Environment!=app.Environment{return denied("environment mismatch")}
 if slices.Contains(app.DeniedOperations,op.Name){return denied("operation explicitly denied")}
 if err:=ValidateRules(app.PolicyRules,ops);err!=nil{return denied("invalid policy rules")}
 // Enforce canonical identifiers even when using legacy operation grants.
 resources,valid:=extract(op,req.Input)
 if !valid{return denied("invalid resource identifier")}
 grant:=app.PolicyRules==nil&&slices.Contains(app.AllowedOperations,op.Name)
 approval:=slices.Contains(app.ApprovalRequired,op.Name)
 for _,r:=range app.PolicyRules{
  if r.Operation!=op.Name||r.Connection!=""&&r.Connection!=req.Connection||r.Environment!=""&&r.Environment!=app.Environment{continue}
  match:=true
  for k,v:=range r.Resources{canon,_:=canonicalResource(k,v);if resources[k]!=canon{match=false;break}}
  if !match{continue}
  if r.Effect=="deny"{return denied("resource explicitly denied")}
  grant=true;if r.Effect=="approval"{approval=true}
 }
 if !grant{return denied("operation or resource not granted")}
 // Unknown risk/approval metadata cannot weaken a known explicit grant.
 switch op.Risk{case model.RiskRead,model.RiskWrite,model.RiskExternalWrite,model.RiskDestructive,model.RiskAdmin:default:return denied("unknown operation risk")}
 switch op.ApprovalDefault{case model.ApprovalNone,model.ApprovalRequired,model.ApprovalAlways:default:return denied("unknown operation approval mode")}
 if op.Risk==model.RiskDestructive||op.Risk==model.RiskAdmin||op.ApprovalDefault==model.ApprovalAlways||op.ApprovalDefault==model.ApprovalRequired||((strings.EqualFold(app.Environment,"production")||strings.EqualFold(app.Environment,"prod"))&&op.Risk!=model.RiskRead){approval=true}
 if approval{return model.PolicyDecision{Decision:"allow",Reason:"approval required by risk or policy",ApprovalRequired:true}}
 return model.PolicyDecision{Decision:"allow",Reason:"allowed"}
}

func reviewPathProps(op model.Operation)map[string]any{
 if op.ReviewDigest==""{return nil}
 props,_:=op.InputSchema["properties"].(map[string]any);path,_:=props["path"].(map[string]any);fields,_:=path["properties"].(map[string]any);return fields
}
func supportedResource(op model.Operation,key string)bool{
 if op.ReviewDigest!=""{if !strings.HasPrefix(key,"path."){return false};_,ok:=reviewPathProps(op)[strings.TrimPrefix(key,"path.")];return ok}
 return key!=""&&key==resourceKind(op.Name)
}
