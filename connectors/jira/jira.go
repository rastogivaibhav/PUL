package jira

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vaibhav/pul/internal/connector"
	"github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/outbound"
	"github.com/vaibhav/pul/internal/secret"
)

type Jira struct {
	client                *http.Client
	baseURL, email, token string
	secrets               secret.Store
	maxRetries            int
}

func New(secrets ...secret.Store) *Jira {
	var st secret.Store
	if len(secrets) > 0 {
		st = secrets[0]
	}
	return &Jira{secrets: st, maxRetries: 2}
}
func (j *Jira) Provider() string { return "jira" }
func (j *Jira) Operations() []model.Operation {
	return []model.Operation{{Name: "ticket.jira.search", Domain: "ticket", Provider: "jira", Verb: "search", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone, Description: "Search Jira issues", RequiredInput: []string{"jql"}}, {Name: "ticket.jira.create", Domain: "ticket", Provider: "jira", Verb: "create", Risk: model.RiskWrite, ApprovalDefault: model.ApprovalRequired, Description: "Create Jira issue", RequiredInput: []string{"project", "summary", "issueType"}}, {Name: "ticket.jira.transition", Domain: "ticket", Provider: "jira", Verb: "transition", Risk: model.RiskWrite, ApprovalDefault: model.ApprovalRequired, Description: "Transition Jira issue", RequiredInput: []string{"issueKey", "transitionId"}}}
}
func (j *Jira) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
 local:=*j;j=&local
 if err:=connector.ValidateRequest(j.Operations(),req);err!=nil{return nil,err}
	if err := connector.MustMatch(req, "ticket.jira."); err != nil {
		return nil, err
	}
	j.load()
	if j.baseURL == "" || j.email == "" || j.token == "" {
 if req.Mode=="live"{return nil,connector.ErrCredentialsMissing}
		return map[string]any{"provider": "jira", "operation": req.Operation, "mode": "dry_run", "message": "set connector/jira/base_url, email, token secrets for live Jira calls"}, nil
	}
	switch req.Operation {
	case "ticket.jira.search":
		return j.search(ctx, req)
	case "ticket.jira.create":
		return j.create(ctx, req)
	case "ticket.jira.transition":
		return j.transition(ctx, req)
	default:
		return nil, fmt.Errorf("unsupported operation %s", req.Operation)
	}
}
func (j *Jira) load() {
	if j.baseURL == "" {
		j.baseURL = j.lookup("base_url")
	}
	if j.email == "" {
		j.email = j.lookup("email")
	}
	if j.token == "" {
		j.token = j.lookup("token")
	}
	j.baseURL = strings.TrimRight(j.baseURL, "/")
}
func (j *Jira) lookup(name string) string {
	if j.secrets != nil {
		if b, ok, err := j.secrets.Get("connector/jira/" + name); err == nil && ok {
			return string(b)
		}
	}
	env := secret.EnvStore{Prefix: "PUL_"}
	if b, ok, _ := env.Get("connector/jira/" + name); ok {
		return string(b)
	}
	return ""
}
func (j *Jira) search(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
	if err := connector.Require(req.Input, "jql"); err != nil {
		return nil, err
	}
	q:=url.Values{"jql":{connector.String(req.Input,"jql")},"maxResults":{"20"},"fields":{"summary,status"}};if page:=connector.String(req.Input,"page_token");page!=""{q.Set("nextPageToken",page)}
 return j.api(ctx,"GET","/rest/api/3/search/jql?"+q.Encode(),nil)
}
func (j *Jira) create(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
	if err := connector.Require(req.Input, "project", "summary", "issueType"); err != nil {
		return nil, err
	}
	fields := map[string]any{"project": map[string]any{"key": connector.String(req.Input, "project")}, "summary": connector.String(req.Input, "summary"), "issuetype": map[string]any{"name": connector.String(req.Input, "issueType")}}
	if d := connector.String(req.Input, "description"); d != "" {
		paragraphs:=[]any{};for _,line:=range strings.Split(strings.ReplaceAll(d,"\r\n","\n"),"\n"){paragraph:=map[string]any{"type":"paragraph"};if line!=""{paragraph["content"]=[]any{map[string]any{"type":"text","text":line}}};paragraphs=append(paragraphs,paragraph)};fields["description"]=map[string]any{"type":"doc","version":1,"content":paragraphs}
	}
	return j.api(ctx, "POST", "/rest/api/3/issue", map[string]any{"fields": fields})
}
func (j *Jira) transition(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
	if err := connector.Require(req.Input, "issueKey", "transitionId"); err != nil {
		return nil, err
	}
	return j.api(ctx, "POST", "/rest/api/3/issue/"+url.PathEscape(connector.String(req.Input, "issueKey"))+"/transitions", map[string]any{"transition": map[string]any{"id": connector.String(req.Input, "transitionId")}})
}
func (j *Jira) api(ctx context.Context, method, path string, payload any) (map[string]any, error) {
	var body []byte
	if payload != nil {
		body, _ = json.Marshal(payload)
	}
	var lastErr error
	retries := j.maxRetries
	if method != "GET" { retries=0 }
	for attempt := 0; attempt <= retries; attempt++ {
		var rdr io.Reader
		if body != nil {
			rdr = bytes.NewReader(body)
		}
		r, err := http.NewRequestWithContext(ctx, method, j.baseURL+path, rdr)
		if err != nil {
			return nil, err
		}
		r.Header.Set("authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(j.email+":"+j.token)))
		r.Header.Set("accept", "application/json")
		if payload != nil {
			r.Header.Set("content-type", "application/json")
		}
		host,err:=outbound.Host(j.baseURL);if err!=nil{return nil,err}
  configured,err:=url.Parse(j.baseURL);if err!=nil||configured.RawQuery!=""||configured.Path!=""&&configured.Path!="/"{return nil,fmt.Errorf("provider base URL must be an HTTPS origin")}
  baseClient:=j.client;if baseClient==nil{baseClient=outbound.Client(25*time.Second,host)}
  client:=*baseClient
		client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
		resp, err := client.Do(r)
		if err != nil {
			lastErr = connector.TransportError("jira")
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*250*time.Millisecond){break}
 continue
		}
		raw,readErr := outbound.ReadBounded(resp.Body,256*1024)
 _=resp.Body.Close();if readErr!=nil{return nil,readErr}
		if resp.StatusCode==204&&method=="POST"&&strings.HasSuffix(path,"/transitions")&&len(raw)==0{return map[string]any{"statusCode":204},nil}
 var out map[string]any
		decodeErr := json.Unmarshal(raw, &out)
 if resp.StatusCode>=200&&resp.StatusCode<300&&(decodeErr!=nil||out==nil){return nil,fmt.Errorf("invalid provider JSON response")}
		if out == nil {
			out = map[string]any{}
		}
		out["statusCode"] = resp.StatusCode
		if resp.StatusCode == http.StatusTooManyRequests {return nil,connector.HTTPError("jira",429)}
 if resp.StatusCode >= 500 {
			lastErr = connector.HTTPError("jira",resp.StatusCode)
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*350*time.Millisecond){break}
 continue
		}
		if resp.StatusCode >= 300 {
			return nil, connector.HTTPError("jira",resp.StatusCode)
		}
		return out, nil
	}
	return nil, lastErr
}
func (j *Jira) Health(ctx context.Context) error {
 local:=*j;j=&local
	j.load()
	if j.baseURL == "" || j.email == "" || j.token == "" {
		return fmt.Errorf("jira credentials not configured")
	}
	return nil
}
