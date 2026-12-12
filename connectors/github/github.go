package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/vaibhav/pul/internal/connector"
	"github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/outbound"
	"github.com/vaibhav/pul/internal/secret"
)

type GitHub struct {
	client     *http.Client
	token      string
	secrets    secret.Store
	baseURL    string
	maxRetries int
	scoped bool
}

func New(secrets ...secret.Store) *GitHub {
	var st secret.Store
	if len(secrets) > 0 {
		st = secrets[0]
	}
	return &GitHub{client: outbound.Client(20*time.Second,"api.github.com"), secrets: st, baseURL: "https://api.github.com", maxRetries: 2}
}
// NewScoped holds one explicitly supplied credential; it must never use legacy fallback.
func NewScoped(token string)*GitHub{
 g:=New();g.token=token;g.scoped=true
 return g
}
func (g *GitHub) VerifyIdentity(ctx context.Context)(string,[]string,error){
 if g.token==""{return "",nil,fmt.Errorf("credential missing")}
 req,err:=http.NewRequestWithContext(ctx,"GET",g.baseURL+"/user",nil);if err!=nil{return "",nil,err}
 req.Header.Set("Authorization","Bearer "+g.token);req.Header.Set("Accept","application/vnd.github+json")
 client:=*g.client;client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 resp,err:=client.Do(req);if err!=nil{return "",nil,fmt.Errorf("GitHub identity verification failed")};defer resp.Body.Close()
 if resp.StatusCode!=200{return "",nil,fmt.Errorf("GitHub identity verification rejected")}
 var account struct{ID json.Number `json:"id"`}
 raw,err:=outbound.ReadBounded(resp.Body,64<<10);if err!=nil{return "",nil,err}
 dec:=json.NewDecoder(bytes.NewReader(raw));dec.UseNumber()
 if err:=dec.Decode(&account);err!=nil||account.ID==""||account.ID=="0"{return "",nil,fmt.Errorf("GitHub identity response invalid")}
 if err:=dec.Decode(new(any));err!=io.EOF{return "",nil,fmt.Errorf("invalid identity response")};return account.ID.String(),nil,nil
}
func (g *GitHub) Provider() string { return "github" }
func (g *GitHub) Operations() []model.Operation {
	return []model.Operation{{Name: "repo.github.search_code", Domain: "repo", Provider: "github", Verb: "search_code", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone, Description: "Search GitHub code", RequiredInput: []string{"query"}}, {Name: "repo.github.create_issue", Domain: "repo", Provider: "github", Verb: "create_issue", Risk: model.RiskWrite, ApprovalDefault: model.ApprovalRequired, Description: "Create GitHub issue", RequiredInput: []string{"owner", "repo", "title"}}, {Name: "repo.github.comment_issue", Domain: "repo", Provider: "github", Verb: "comment_issue", Risk: model.RiskExternalWrite, ApprovalDefault: model.ApprovalRequired, Description: "Comment on GitHub issue", RequiredInput: []string{"owner", "repo", "issue_number", "body"}}}
}
func (g *GitHub) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
 local:=*g;g=&local
 if err:=connector.ValidateRequest(g.Operations(),req);err!=nil{return nil,err}
	if err := connector.MustMatch(req, "repo.github."); err != nil {
		return nil, err
	}
	if g.token==""&&g.scoped{return nil,connector.ErrCredentialsMissing}
 if g.token == "" {g.token = g.lookupToken()}
	if g.token == "" {
 if req.Mode=="live"{return nil,connector.ErrCredentialsMissing}
		return map[string]any{"provider": "github", "operation": req.Operation, "mode": "dry_run", "message": "set connector/github/token secret or PUL_CONNECTOR_GITHUB_TOKEN for live GitHub calls"}, nil
	}
	switch req.Operation {
	case "repo.github.search_code":
		return g.search(ctx, req)
	case "repo.github.create_issue":
		return g.createIssue(ctx, req)
	case "repo.github.comment_issue":
		return g.commentIssue(ctx, req)
	default:
		return nil, fmt.Errorf("unsupported operation %s", req.Operation)
	}
}
func (g *GitHub) lookupToken() string {
	if g.secrets != nil {
		if b, ok, err := g.secrets.Get("connector/github/token"); err == nil && ok {
			return string(b)
		}
	}
	env := secret.EnvStore{Prefix: "PUL_"}
	if b, ok, _ := env.Get("connector/github/token"); ok {
		return string(b)
	}
	return ""
}
func (g *GitHub) api(ctx context.Context, method, path string, payload any) (map[string]any, error) {
	var body io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, g.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	r.Header.Set("authorization", "Bearer "+g.token)
	r.Header.Set("accept", "application/vnd.github+json")
	if payload != nil {
		r.Header.Set("content-type", "application/json")
	}
	var lastErr error
	retries := g.maxRetries
	if method != "GET" { retries=0 }
	for attempt := 0; attempt <= retries; attempt++ {
		client := *g.client
		client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
		resp, err := client.Do(r.Clone(ctx))
		if err != nil {
			lastErr = connector.TransportError("github")
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*200*time.Millisecond){break}
 continue
		}
		b,readErr := outbound.ReadBounded(resp.Body,256*1024)
 _=resp.Body.Close();if readErr!=nil{return nil,readErr}
		var out map[string]any
		decodeErr := json.Unmarshal(b, &out)
 if resp.StatusCode>=200&&resp.StatusCode<300&&(decodeErr!=nil||out==nil){return nil,connector.MalformedResponse("github",resp.StatusCode)}
		if resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0" {
			return nil,connector.HTTPError("github",429)
		}
		if resp.StatusCode == http.StatusTooManyRequests {return nil,connector.HTTPError("github",429)}
 if resp.StatusCode >= 500 {
			lastErr = connector.HTTPError("github",resp.StatusCode)
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*300*time.Millisecond){break}
 continue
		}
		if resp.StatusCode >= 300 {
			return nil, connector.HTTPError("github",resp.StatusCode)
		}
		if out == nil {
			out = map[string]any{}
		}
		out["statusCode"] = resp.StatusCode
		return out, nil
	}
	return nil, lastErr
}
func (g *GitHub) search(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
	if err := connector.Require(req.Input, "query"); err != nil {
		return nil, err
	}
	q:=url.Values{"q":{connector.String(req.Input,"query")},"per_page":{"10"}};if page:=connector.String(req.Input,"page");page!=""{q.Set("page",page)}
 return g.api(ctx,"GET","/search/code?"+q.Encode(),nil)
}
func (g *GitHub) createIssue(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
	if err := connector.Require(req.Input, "owner", "repo", "title"); err != nil {
		return nil, err
	}
	payload := map[string]any{"title": connector.String(req.Input, "title"), "body": connector.String(req.Input, "body")}
	return g.api(ctx, "POST", fmt.Sprintf("/repos/%s/%s/issues", connector.String(req.Input, "owner"), connector.String(req.Input, "repo")), payload)
}
func (g *GitHub) commentIssue(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
	if err := connector.Require(req.Input, "owner", "repo", "issue_number", "body"); err != nil {
		return nil, err
	}
	n := fmt.Sprintf("%v", req.Input["issue_number"]);if v,ok:=req.Input["issue_number"].(float64);ok{n=fmt.Sprintf("%.0f",v)}
	payload := map[string]any{"body": connector.String(req.Input, "body")}
	return g.api(ctx, "POST", fmt.Sprintf("/repos/%s/%s/issues/%s/comments", connector.String(req.Input, "owner"), connector.String(req.Input, "repo"), n), payload)
}
func (g *GitHub) Health(ctx context.Context) error {if g.token!=""||!g.scoped&&g.lookupToken()!=""{return nil};return connector.ErrCredentialsMissing}
