package discovery

import (
 "encoding/base64"
 "encoding/json"
 "fmt"
 "sort"
 "strconv"
 "strings"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/policy"
)

// Fixed reviewed examples, never provider output, policy values, or credentials.
// Examples are syntax illustrations, not grants to the sample resources.
var examples=map[string]map[string]any{
 "repo.github.search_code":{"query":"example"},
 "repo.github.create_issue":{"owner":"example","repo":"project","title":"Example issue"},
 "repo.github.comment_issue":{"owner":"example","repo":"project","issue_number":"1","body":"Example comment"},
 "email.gmail.search":{"query":"subject:example"},
 "email.gmail.read":{"message_id":"example"},
 "email.gmail.draft":{"to":"example@example.invalid","subject":"Example","body":"Example draft"},
 "chat.slack.auth_test":{},
 "chat.slack.post_message":{"channel":"C123","text":"Example message"},
 "chat.slack.create_channel":{"name":"example"},
 "ticket.jira.search":{"jql":"project = EXAMPLE"},
 "ticket.jira.create":{"project":"EXAMPLE","summary":"Example issue","issueType":"Task"},
 "ticket.jira.transition":{"issueKey":"EXAMPLE-1","transitionId":"1"},
 "ticket.servicenow.search":{"query":"active=true"},
 "ticket.servicenow.create":{"short_description":"Example ticket"},
 "ticket.servicenow.update":{"sys_id":"0123456789abcdef0123456789abcdef","short_description":"Example update"},
 "incident.servicenow.create":{"short_description":"Example incident"},
 "incident.servicenow.update":{"sys_id":"0123456789abcdef0123456789abcdef","short_description":"Example update"},
 "economics.ons.datasets":{},
 "economics.ons.dataset":{"dataset_id":"cpih01"},
 "environment.ea.latest_readings":{"station_id":"2200TH"},
 "company.companies_house.profile":{"company_number":"12345678"},
 "company.companies_house.search":{"query":"Example"},
 "api.rest.get":{"url":"https://example.com/"},
 "api.rest.post":{"url":"https://example.com/","body":map[string]any{"example":true}},
}
func Example(op model.Operation)(map[string]any,bool){
 if op.ReviewDigest!=""&&op.ExecutionMode=="native"{return connector.ReviewedExample(op)}
 example,ok:=examples[op.Name];if !ok||op.ExecutionMode!="native"||op.InputSchema==nil{return nil,false}
 raw,_:=json.Marshal(example);var out map[string]any;if json.Unmarshal(raw,&out)!=nil||connector.ValidateInput(op,out)!=nil{return nil,false};return out,true
}
// Discovery is conservative potential authorization, not a credential or a
// dispatch grant. Evaluate exact rule candidates through the real policy
// engine. No raw policy constraint is returned in the sample.
func Visible(app model.App,op model.Operation,ops []model.Operation,connection string)bool{
 if op.ExecutionMode=="catalog_only"{return false}
 sample,ok:=Example(op);if !ok{sample=map[string]any{}}
 if app.PolicyRules==nil{return policy.EvaluateRequest(app,op,model.ExecutionRequest{Connection:connection,Input:sample},ops).Decision=="allow"}
 for _,rule:=range app.PolicyRules{
  if rule.Operation!=op.Name||rule.Effect=="deny"{continue}
  conn:=rule.Connection;if connection!=""{if conn!=""&&conn!=connection{continue};conn=connection}
  in:=map[string]any{};raw,_:=json.Marshal(sample);_ = json.Unmarshal(raw,&in)
  for k,v:=range rule.Resources{switch k{case "repository":owner,repo,_:=strings.Cut(v,"/");in["owner"]=owner;in["repo"]=repo;case "channel":in["channel"]=v;case "message":in["message_id"]=v;default:if op.ReviewDigest!=""&&strings.HasPrefix(k,"path."){path,ok:=in["path"].(map[string]any);if !ok{path=map[string]any{};in["path"]=path};path[strings.TrimPrefix(k,"path.")]=v}}}
  if policy.EvaluateRequest(app,op,model.ExecutionRequest{Connection:conn,Input:in},ops).Decision=="allow"{return true}
 };return false
}
type Page struct{Operations []model.Operation `json:"operations"`;NextPageToken string `json:"nextPageToken,omitempty"`}
func Search(ops []model.Operation,query,provider,risk,scope,token string,limit int)(Page,error){
 out:=Page{Operations:[]model.Operation{}}
 if len(query)>256||len(provider)>64||len(risk)>32||limit<1||limit>100{return out,fmt.Errorf("invalid search filters")}
 query=strings.ToLower(strings.TrimSpace(query))
 type hit struct{op model.Operation;score int}
 hits:=[]hit{}
 normalize:=strings.NewReplacer("."," ","_"," ","-"," ")
 for _,op:=range ops{
  if provider!=""&&provider!=op.Provider||risk!=""&&risk!=string(op.Risk){continue}
  name:=strings.ToLower(op.Name)
  words:=normalize.Replace(strings.ToLower(op.Name+" "+op.Description+" "+op.Provider+" "+op.Verb+" "+op.Domain))
  match:=true;for _,word:=range strings.Fields(normalize.Replace(query)){if !strings.Contains(words,word){match=false;break}}
  if !match{continue}
  score:=0;if query!=""&&name==query{score=100}else if query!=""&&strings.Contains(normalize.Replace(name),normalize.Replace(query)){score=10}
  hits=append(hits,hit{op,score})
 }
 sort.Slice(hits,func(i,j int)bool{if hits[i].score!=hits[j].score{return hits[i].score>hits[j].score};return hits[i].op.Name<hits[j].op.Name})
 ordered:=make([]model.Operation,0,len(hits));for _,h:=range hits{ordered=append(ordered,h.op)}
 digest:=model.Digest([]any{"pul-search-v1",scope,query,provider,risk,limit,ordered})
 start:=0
 if token!=""{if len(token)>256{return out,fmt.Errorf("invalid page token")};raw,err:=base64.RawURLEncoding.DecodeString(token);if err!=nil{return out,fmt.Errorf("invalid page token")};off,key,ok:=strings.Cut(string(raw),"|");start,err=strconv.Atoi(off);if !ok||err!=nil||key!=digest||start<1||start>=len(ordered){return out,fmt.Errorf("stale or invalid page token")}}
 end:=start+limit;if end>len(ordered){end=len(ordered)}
 out.Operations=ordered[start:end];if end<len(ordered){out.NextPageToken=base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(end)+"|"+digest))}
 return out,nil
}
func ConnectionRequirement(op model.Operation)string{
 if op.ReviewDigest!=""&&op.ExecutionMode=="native"{return "named_connection"}
 switch op.Provider{case "github","gmail","slack":return "named_connection";case "jira","servicenow","companies_house":return "legacy_explicit_compatibility";case "rest":if op.Risk!=model.RiskRead{return "blocked_named_write_adapter_missing"};return "operator_https_allowlist";case "ons","environment_agency":return "public_read";default:return "operator_review_required"}
}
type Description struct{
 Operation model.Operation `json:"operation"`
 OutputSchema map[string]any `json:"outputSchema"`
 Example map[string]any `json:"example,omitempty"`
 ConnectionRequirement string `json:"connectionRequirement"`
 Notice string `json:"notice"`
}
func Describe(op model.Operation)Description{
 example,_:=Example(op)
 return Description{op,map[string]any{"type":"object","description":"PUL execution envelope; provider output is operation-dependent and not exhaustively typed","properties":map[string]any{"status":map[string]any{"type":"string"},"receiptId":map[string]any{"type":"string"},"output":map[string]any{"type":"object"},"providerEffect":map[string]any{"type":"string"}}},example,ConnectionRequirement(op),"Discovery indicates potential policy permission, not provider readiness or authorization of example resources. Actual request is revalidated."}
}
