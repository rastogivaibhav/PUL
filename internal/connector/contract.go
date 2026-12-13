package connector

import(
 "encoding/json"
 "fmt"
 "regexp"
 "sort"
 "strings"
 "unicode/utf8"

 "github.com/vaibhav/pul/internal/model"
)

type field struct{kind string;max int;pattern string}
func str(max int)field{return field{"string",max,""}}
func pat(max int,p string)field{return field{"string",max,p}}
type definition struct{required,optional map[string]field}
var definitions=map[string]definition{
 "repo.github.search_code":{map[string]field{"query":str(500)},map[string]field{"page":pat(4,"^[1-9][0-9]{0,3}$")}},
 "repo.github.create_issue":{map[string]field{"owner":pat(39,"^[A-Za-z0-9][A-Za-z0-9-]*$"),"repo":pat(100,"^[A-Za-z0-9_.-]+$"),"title":str(256)},map[string]field{"body":str(65536)}},
 "repo.github.comment_issue":{map[string]field{"owner":pat(39,"^[A-Za-z0-9][A-Za-z0-9-]*$"),"repo":pat(100,"^[A-Za-z0-9_.-]+$"),"issue_number":{kind:"positive_integer"},"body":str(65536)},nil},
 "email.gmail.search":{map[string]field{"query":str(2048)},map[string]field{"page_token":str(2048)}},
 "email.gmail.read":{map[string]field{"message_id":pat(128,"^[A-Za-z0-9_-]+$")},nil},
 "email.gmail.draft":{map[string]field{"to":pat(1024,"^[^\\r\\n]+$"),"subject":pat(998,"^[^\\r\\n]+$"),"body":str(65536)},nil},
 "chat.slack.auth_test":{map[string]field{},nil},
 "chat.slack.post_message":{map[string]field{"channel":pat(64,"^[CGD][A-Z0-9]{2,63}$"),"text":str(40000)},nil},
 "chat.slack.create_channel":{map[string]field{"name":pat(80,"^[a-z0-9_-]+$")},nil},
 "ticket.jira.search":{map[string]field{"jql":str(4096)},map[string]field{"page_token":str(2048)}},
 "ticket.jira.create":{map[string]field{"project":pat(64,"^[A-Za-z][A-Za-z0-9_]*$"),"summary":str(256),"issueType":str(100)},map[string]field{"description":str(65536)}},
 "ticket.jira.transition":{map[string]field{"issueKey":pat(128,"^[A-Za-z][A-Za-z0-9_]*-[1-9][0-9]*$"),"transitionId":pat(32,"^[0-9]+$")},nil},
 "ticket.servicenow.search":{map[string]field{"query":str(4096)},map[string]field{"offset":pat(6,"^(0|[1-9][0-9]{0,5})$")}},
 "ticket.servicenow.create":{map[string]field{"short_description":str(256)},map[string]field{"description":str(65536),"priority":str(16),"state":str(32)}},
 "ticket.servicenow.update":{map[string]field{"sys_id":pat(32,"^[A-Fa-f0-9]{32}$")},map[string]field{"short_description":str(256),"description":str(65536),"priority":str(16),"state":str(32)}},
 "incident.servicenow.create":{map[string]field{"short_description":str(256)},map[string]field{"description":str(65536),"priority":str(16),"state":str(32)}},
 "incident.servicenow.update":{map[string]field{"sys_id":pat(32,"^[A-Fa-f0-9]{32}$")},map[string]field{"short_description":str(256),"description":str(65536),"priority":str(16),"state":str(32)}},
 "economics.ons.datasets":{map[string]field{},map[string]field{"offset":pat(6,"^(0|[1-9][0-9]{0,5})$")}},
 "economics.ons.dataset":{map[string]field{"dataset_id":pat(128,"^[A-Za-z0-9_-]+$")},nil},
 "environment.ea.latest_readings":{map[string]field{"station_id":pat(128,"^[A-Za-z0-9_-]+$")},nil},
 "company.companies_house.profile":{map[string]field{"company_number":pat(8,"^[A-Za-z0-9]{8}$")},nil},
 "company.companies_house.search":{map[string]field{"query":str(200)},map[string]field{"offset":pat(6,"^(0|[1-9][0-9]{0,5})$")}},
 "api.rest.get":{map[string]field{"url":str(8192)},map[string]field{"headers":{kind:"object"}}},
 "api.rest.post":{map[string]field{"url":str(8192)},map[string]field{"headers":{kind:"object"},"body":{kind:"json"}}},
}
func Describe(op model.Operation)model.Operation{
 if op.ExecutionMode=="catalog_only"{op.Retry="never";return op}
 d,ok:=definitions[op.Name];if !ok{return op}
 op.Version="legacy-v1";op.Maturity="L3_typed_connector";op.ExecutionMode="native";op.Retry="never"
 switch op.Provider{
 case "github":op.AllowedHosts=[]string{"api.github.com"};op.AuthSchemes=[]string{"bearer"}
 case "gmail":op.AllowedHosts=[]string{"gmail.googleapis.com"};op.AuthSchemes=[]string{"bearer"}
 case "slack":op.AllowedHosts=[]string{"slack.com"};op.AuthSchemes=[]string{"bearer"}
 case "jira","servicenow":op.AuthSchemes=[]string{"basic"}
 case "ons":op.AllowedHosts=[]string{"api.beta.ons.gov.uk"}
 case "environment_agency":op.AllowedHosts=[]string{"environment.data.gov.uk"}
 case "companies_house":op.AllowedHosts=[]string{"api.company-information.service.gov.uk"};op.AuthSchemes=[]string{"basic"}
 case "rest":op.Maturity="L1_generic_rest"
 }
 if op.Risk==model.RiskRead&&(op.Provider=="github"||op.Provider=="gmail"||op.Provider=="jira"||op.Provider=="servicenow"){op.Retry="safe_read"}
 props:=map[string]any{};required:=[]string{}
 for k,v:=range d.required{props[k]=schema(v);required=append(required,k)}
 for k,v:=range d.optional{props[k]=schema(v)}
 // Preserve deterministic approval fingerprints across map iteration.
 sort.Strings(required)
 op.InputSchema=map[string]any{"type":"object","properties":props,"required":required,"additionalProperties":false}
 return op
}
func schema(v field)map[string]any{
 if v.kind=="json"{return map[string]any{}}
 if v.kind=="positive_integer"{return map[string]any{"anyOf":[]any{map[string]any{"type":"integer","minimum":1,"maximum":999999999999999},map[string]any{"type":"string","pattern":"^[1-9][0-9]{0,14}$"}}}}
 s:=map[string]any{"type":v.kind};if v.kind=="string"{s["minLength"]=1;s["maxLength"]=v.max;if v.pattern!=""{s["pattern"]=v.pattern}};return s
}
var positive=regexp.MustCompile("^[1-9][0-9]{0,14}$")
func ValidateInput(op model.Operation,input map[string]any)error{
 if op.ExecutionMode=="catalog_only"{return fmt.Errorf("catalogue operation is not executable")}
 if op.ReviewDigest!=""{return ValidateReviewedInput(op,input)}
 d,ok:=definitions[op.Name];if !ok{return nil} // trusted embedded fixture/custom native adapter
 raw,err:=json.Marshal(input);if err!=nil||len(raw)>1<<20{return fmt.Errorf("input exceeds contract size")}
 for k:=range d.required{if _,ok:=input[k];!ok{return fmt.Errorf("missing required input: %s",k)}}
 for k,v:=range input{
  f,ok:=d.required[k];if !ok{f,ok=d.optional[k]};if !ok{return fmt.Errorf("unknown input field")}
  switch f.kind{
  case "string":s,ok:=v.(string);if !ok||strings.TrimSpace(s)==""||!utf8.ValidString(s)||len(s)>f.max||strings.ContainsRune(s,0){return fmt.Errorf("invalid input field: %s",k)}
   if f.pattern!=""&&!regexp.MustCompile(f.pattern).MatchString(s){return fmt.Errorf("invalid input field: %s",k)}
   if op.Name=="email.gmail.draft"&&(k=="to"||k=="subject"){for _,ch:=range s{if ch<32||ch==127{return fmt.Errorf("invalid message header")}}}
   if k=="repo"&&(s=="."||s==".."||strings.HasSuffix(strings.ToLower(s),".git")){return fmt.Errorf("invalid repository")}
  case "positive_integer":
   var n string
   switch x:=v.(type){case string:n=x;case float64:n=fmt.Sprintf("%.0f",x);if x!=float64(int64(x)){return fmt.Errorf("invalid issue number")};case int:n=fmt.Sprint(x);default:return fmt.Errorf("invalid issue number")}
   if !positive.MatchString(n){return fmt.Errorf("invalid issue number")}
  case "object":if _,ok:=v.(map[string]any);!ok{return fmt.Errorf("invalid object input")}
  }
 }
 return nil
}
func ValidateRequest(ops []model.Operation,req model.ExecutionRequest)error{
 for _,op:=range ops{if op.Name==req.Operation{return ValidateInput(op,req.Input)}}
 return fmt.Errorf("unknown connector operation")
}
