package project

import (
 "errors"
 "fmt"
 "sort"
 "time"

 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/model"
)

type Plan struct{
 Project string `json:"project"`
 Profile string `json:"profile"`
 AppID string `json:"appId"`
 Environment string `json:"environment"`
 BaseRevision uint64 `json:"baseRevision"`
 BeforeRules []model.PolicyRule `json:"beforeRules"`
 BeforeAllow []string `json:"beforeLegacyAllow"`
 BeforeDeny []string `json:"beforeLegacyDeny"`
 BeforeApproval []string `json:"beforeLegacyApproval"`
 AfterRules []model.PolicyRule `json:"afterRules"`
 ConnectorLocks map[string]string `json:"connectorLocks"`
 Bindings map[string]string `json:"bindings"`
 Digest string `json:"digest"`
}
func MakePlan(p Project,app model.App,profile string,bindings map[string]string,ops []model.Operation,connections []connections.Connection,now time.Time)(Plan,error){
 var out Plan
 if app.Status!="active"||app.Environment!="local"{return out,errors.New("only active local applications may receive project profiles")}
 if err:=Validate(p,ops);err!=nil{return out,err}
 selected,ok:=p.Profiles[profile];if !ok{return out,errors.New("unknown profile")}
 if len(bindings)!=len(p.Connections){return out,errors.New("explicit binding required for every alias")}
 known:=map[string]model.Operation{};for _,op:=range ops{known[op.Name]=op}
 byID:=map[string]connections.Connection{};for _,c:=range connections{byID[c.ID]=c}
 bound:=map[string]connections.Connection{};used:=map[string]bool{}
 for alias,hint:=range p.Connections{
  id:=bindings[alias];c,ok:=byID[id]
  if !ok||used[id]||!bindingID.MatchString(id)||provider(hint)!=provider(id)||c.Provider!=provider(id)||c.AppID!=app.ID||c.Environment!=app.Environment||c.Status!="active"||c.ExpiresAt!=nil&&!now.Before(*c.ExpiresAt){return out,errors.New("unavailable, ambiguous or foreign local binding")}
  used[id]=true;bound[alias]=c
 }
 rules:=[]model.PolicyRule{};locks:=map[string]string{};seen:=map[string]bool{}
 for _,entry:=range profileRules(selected){
  r:=entry.rule;op:=known[r.Operation];c:=bound[r.Connection];allowed:=false;for _,name:=range c.Operations{if name==op.Name{allowed=true;break}}
  if !allowed{return out,errors.New("binding lacks operation grant")}
  rule:=model.PolicyRule{Effect:entry.effect,Operation:r.Operation,Connection:c.ID,Environment:app.Environment,Resources:r.Resources}
  digest:=model.Digest(rule);if seen[digest]{return out,errors.New("duplicate effective rule")};seen[digest]=true
  rules=append(rules,rule);locks[op.Name]=model.Digest(op)
 }
 sort.Slice(rules,func(i,j int)bool{return model.Digest(rules[i])<model.Digest(rules[j])})
 out=Plan{Project:p.Project,Profile:profile,AppID:app.ID,Environment:app.Environment,BaseRevision:app.PolicyRevision,BeforeRules:app.PolicyRules,BeforeAllow:app.AllowedOperations,BeforeDeny:app.DeniedOperations,BeforeApproval:app.ApprovalRequired,AfterRules:rules,ConnectorLocks:locks,Bindings:bindings}
 // Bind complete prior app state, chosen profile and connection metadata
 // without exporting account IDs, credential refs, tokens or token hashes.
 bindingVersions:=map[string]string{};for alias,c:=range bound{bindingVersions[alias]=model.Digest(c)}
 out.Digest=model.Digest([]any{"pul-config-plan-v1",out,p,model.Digest(app),bindingVersions})
 return out,nil
}
func Export(app model.App)(Project,error){
 if app.ConnectorLocks==nil||app.ConfigProject==""||app.ConfigProfile==""||len(app.AllowedOperations)+len(app.DeniedOperations)+len(app.ApprovalRequired)!=0{return Project{},errors.New("app policy cannot be faithfully exported as a project profile")}
 p:=Project{Version:1,Project:app.ConfigProject,Connections:map[string]string{},Profiles:map[string]Profile{}}
 ids:=map[string]bool{};for _,r:=range app.PolicyRules{if !bindingID.MatchString(r.Connection)||r.Environment!="local"{return Project{},errors.New("unsupported policy binding")};ids[r.Connection]=true}
 sorted:=[]string{};for id:=range ids{sorted=append(sorted,id)};sort.Strings(sorted)
 aliases:=map[string]string{};for i,id:=range sorted{alias:=fmt.Sprintf("connection%d",i+1);aliases[id]=alias;p.Connections[alias]=provider(id)+":local"+fmt.Sprint(i+1)}
 profile:=Profile{};for _,r:=range app.PolicyRules{rule:=Rule{r.Operation,aliases[r.Connection],r.Resources};switch r.Effect{case "allow":profile.Allow=append(profile.Allow,rule);case "deny":profile.Deny=append(profile.Deny,rule);case "approval":profile.Approval=append(profile.Approval,rule);default:return Project{},errors.New("unsupported effect")}}
 p.Profiles[app.ConfigProfile]=profile;return p,nil
}
