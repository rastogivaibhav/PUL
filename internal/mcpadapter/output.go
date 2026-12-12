package mcpadapter

import (
 "math"
 "regexp"
 "strings"
)

// Only narrow operation-specific scalar and collection projections are
// exposed. Provider content is untrusted data, never instructions. Unknown
// fields, free text bodies, arbitrary URLs, error details and headers stay
// out. This is not a universal detector of secrets encoded in allowed fields.
var sha=regexp.MustCompile("^[a-f0-9]{40}$")
var gmailID=regexp.MustCompile("^[a-f0-9]{16,32}$")
var slackID=regexp.MustCompile("^[A-Z][A-Z0-9]{2,31}$")
var repoName=regexp.MustCompile("^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$")
var pathName=regexp.MustCompile("^[A-Za-z0-9_./-]{1,200}$")
var datasetID=regexp.MustCompile("^[a-z0-9-]{1,64}$")
var secretLike=regexp.MustCompile("(?i)(pul_[a-f0-9]{16,}|gh[pousr]_|github_pat_|xox[a-z]-|ya29[.]|bearer|password|private[_-]?key|secret|token)")
func safeString(v any,pattern *regexp.Regexp,token string)(string,bool){
 s,ok:=v.(string);return s,ok&&pattern.MatchString(s)&&!secretLike.MatchString(s)&&(token==""||!strings.Contains(s,token))
}
func putString(out map[string]any,key string,v any,pattern *regexp.Regexp,token string){if s,ok:=safeString(v,pattern,token);ok{out[key]=s}}
func putNumber(out map[string]any,key string,v any,integer bool){
 n,ok:=v.(float64);if !ok||math.IsNaN(n)||math.IsInf(n,0)||math.Abs(n)>1e12{return}
 if integer&&(n<0||math.Trunc(n)!=n){return};out[key]=n
}
func projectOutput(op string,raw map[string]any,token string)map[string]any{
 if raw==nil{return nil}
 out:=map[string]any{}
 switch op{
 case "repo.github.search_code":
  putNumber(out,"total_count",raw["total_count"],true)
  if v,ok:=raw["incomplete_results"].(bool);ok{out["incomplete_results"]=v}
  items:=[]map[string]any{};list,_:=raw["items"].([]any)
  for i,v:=range list{if i>=10{break};row,ok:=v.(map[string]any);if !ok{continue};item:=map[string]any{}
   putString(item,"path",row["path"],pathName,token);putString(item,"sha",row["sha"],sha,token)
   if repo,ok:=row["repository"].(map[string]any);ok{putString(item,"repository",repo["full_name"],repoName,token);putNumber(item,"repository_id",repo["id"],true)}
   if len(item)>0{items=append(items,item)}
  };if list!=nil{out["items"]=items}
 case "email.gmail.search":
  putNumber(out,"resultSizeEstimate",raw["resultSizeEstimate"],true)
  rows,_:=raw["messages"].([]any);items:=[]map[string]any{}
  for i,v:=range rows{if i>=20{break};row,ok:=v.(map[string]any);if !ok{continue};item:=map[string]any{};putString(item,"id",row["id"],gmailID,token);putString(item,"threadId",row["threadId"],gmailID,token);if len(item)>0{items=append(items,item)}}
  if rows!=nil{out["messages"]=items}
 case "email.gmail.read":
  putString(out,"id",raw["id"],gmailID,token);putString(out,"threadId",raw["threadId"],gmailID,token);putNumber(out,"sizeEstimate",raw["sizeEstimate"],true)
 case "chat.slack.auth_test":
  putString(out,"team_id",raw["team_id"],slackID,token);putString(out,"user_id",raw["user_id"],slackID,token);if v,ok:=raw["ok"].(bool);ok{out["ok"]=v}
 case "economics.ons.datasets":
  data,_:=raw["data"].(map[string]any);putNumber(out,"total_count",data["total_count"],true)
  list,_:=data["items"].([]any);items:=[]map[string]any{}
  for i,v:=range list{if i>=10{break};row,ok:=v.(map[string]any);if !ok{continue};item:=map[string]any{};putString(item,"id",row["id"],datasetID,token);if len(item)>0{items=append(items,item)}}
  if list!=nil{out["items"]=items}
 case "economics.ons.dataset":
  data,_:=raw["data"].(map[string]any);putString(out,"id",data["id"],datasetID,token)
 case "environment.ea.latest_readings":
  data,_:=raw["data"].(map[string]any);list,_:=data["items"].([]any);items:=[]map[string]any{}
  for i,v:=range list{if i>=20{break};row,ok:=v.(map[string]any);if !ok{continue};item:=map[string]any{};putNumber(item,"value",row["value"],false);if len(item)>0{items=append(items,item)}}
  if list!=nil{out["items"]=items}
 // REST GET and writes deliberately remain evidence-only. Gmail bodies,
 // provider paging tokens and arbitrary payloads are not forwarded.
 }
 return out
}
