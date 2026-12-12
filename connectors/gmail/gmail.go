package gmail

import (
	"bytes"
	"context"
	"encoding/base64"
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

type Gmail struct {
	client     *http.Client
	token      string
	secrets    secret.Store
	baseURL    string
	maxRetries int
	scoped bool
}

func New(secrets ...secret.Store) *Gmail {
	var st secret.Store
	if len(secrets) > 0 {
		st = secrets[0]
	}
	return &Gmail{client: outbound.Client(25*time.Second,"gmail.googleapis.com"), secrets: st, baseURL: "https://gmail.googleapis.com", maxRetries: 2}
}
func NewScoped(token string)*Gmail{c:=New();c.token=token;c.scoped=true;return c}
func (g *Gmail) VerifyIdentity(ctx context.Context)(string,[]string,error){
 if g.token==""{return "",nil,fmt.Errorf("credential missing")}
 req,err:=http.NewRequestWithContext(ctx,"GET",g.baseURL+"/gmail/v1/users/me/profile",nil);if err!=nil{return "",nil,fmt.Errorf("identity request invalid")}
 req.Header.Set("Authorization","Bearer "+g.token)
 client:=*g.client;client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 resp,err:=client.Do(req);if err!=nil{return "",nil,fmt.Errorf("identity request failed")};defer resp.Body.Close()
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,64<<10+1));if err!=nil||len(raw)>64<<10||resp.StatusCode!=200{return "",nil,fmt.Errorf("identity verification rejected")}
 var data struct{Email string `json:"emailAddress"`}
 if err:=json.Unmarshal(raw,&data);err!=nil||data.Email==""{return "",nil,fmt.Errorf("Gmail identity unavailable")}
 return data.Email,nil,nil
}
func (g *Gmail) Provider() string { return "gmail" }
func (g *Gmail) Operations() []model.Operation {
	return []model.Operation{{Name: "email.gmail.search", Domain: "email", Provider: "gmail", Verb: "search", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone, Description: "Search Gmail", RequiredInput: []string{"query"}}, {Name: "email.gmail.read", Domain: "email", Provider: "gmail", Verb: "read", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone, Description: "Read Gmail message", RequiredInput: []string{"message_id"}}, {Name: "email.gmail.draft", Domain: "email", Provider: "gmail", Verb: "draft", Risk: model.RiskWrite, ApprovalDefault: model.ApprovalRequired, Description: "Create Gmail draft", RequiredInput: []string{"to", "subject", "body"}}}
}
func (g *Gmail) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
 local:=*g;g=&local
 if err:=connector.ValidateRequest(g.Operations(),req);err!=nil{return nil,err}
	if err := connector.MustMatch(req, "email.gmail."); err != nil {
		return nil, err
	}
	g.load()
	if g.token==""&&g.scoped{return nil,connector.ErrCredentialsMissing}
	if g.token == "" {
 if req.Mode=="live"{return nil,connector.ErrCredentialsMissing}
		return map[string]any{"provider": "gmail", "operation": req.Operation, "mode": "dry_run", "message": "set connector/gmail/token encrypted secret or PUL_CONNECTOR_GMAIL_TOKEN for live Gmail calls; OAuth helper can store the access/refresh-token result into this binding"}, nil
	}
	switch req.Operation {
	case "email.gmail.search":
		if err := connector.Require(req.Input, "query"); err != nil {
			return nil, err
		}
		q:=url.Values{"q":{connector.String(req.Input,"query")},"maxResults":{"20"}};if page:=connector.String(req.Input,"page_token");page!=""{q.Set("pageToken",page)}
 return g.api(ctx,"GET","/gmail/v1/users/me/messages?"+q.Encode(),nil)
	case "email.gmail.read":
		if err := connector.Require(req.Input, "message_id"); err != nil {
			return nil, err
		}
		return g.api(ctx, "GET", "/gmail/v1/users/me/messages/"+url.PathEscape(connector.String(req.Input, "message_id")), nil)
	case "email.gmail.draft":
		if err := connector.Require(req.Input, "to", "subject", "body"); err != nil {
			return nil, err
		}
		raw := fmt.Sprintf("To: %s\r\nSubject: %s\r\n\r\n%s", connector.String(req.Input, "to"), connector.String(req.Input, "subject"), connector.String(req.Input, "body"))
		payload := map[string]any{"message": map[string]any{"raw": base64.RawURLEncoding.EncodeToString([]byte(raw))}}
		return g.api(ctx, "POST", "/gmail/v1/users/me/drafts", payload)
	default:
		return nil, fmt.Errorf("unsupported operation %s", req.Operation)
	}
}
func (g *Gmail) load() {
	if g.token == "" && !g.scoped {
		g.token = lookup(g.secrets, "gmail", "token")
	}
}
func lookup(st secret.Store, provider, name string) string {
	if st != nil {
		if b, ok, err := st.Get("connector/" + provider + "/" + name); err == nil && ok {
			return string(b)
		}
	}
	env := secret.EnvStore{Prefix: "PUL_"}
	if b, ok, _ := env.Get("connector/" + provider + "/" + name); ok {
		return string(b)
	}
	return ""
}
func (g *Gmail) api(ctx context.Context, method, path string, payload any) (map[string]any, error) {
	var body []byte
	if payload != nil {
		body, _ = json.Marshal(payload)
	}
	var lastErr error
	retries := g.maxRetries
	if method != "GET" { retries=0 }
	for attempt := 0; attempt <= retries; attempt++ {
		var rdr io.Reader
		if body != nil {
			rdr = bytes.NewReader(body)
		}
		r, err := http.NewRequestWithContext(ctx, method, g.baseURL+path, rdr)
		if err != nil {
			return nil, err
		}
		r.Header.Set("authorization", "Bearer "+g.token)
		r.Header.Set("accept", "application/json")
		if payload != nil {
			r.Header.Set("content-type", "application/json")
		}
		client := *g.client
		client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
		resp, err := client.Do(r)
		if err != nil {
			lastErr = connector.TransportError("gmail")
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*250*time.Millisecond){break}
 continue
		}
		raw,readErr := outbound.ReadBounded(resp.Body,256*1024)
 _=resp.Body.Close();if readErr!=nil{return nil,readErr}
		var out map[string]any
		decodeErr := json.Unmarshal(raw, &out)
 if resp.StatusCode>=200&&resp.StatusCode<300&&(decodeErr!=nil||out==nil){return nil,connector.MalformedResponse("gmail",resp.StatusCode)}
		if out == nil {
			out = map[string]any{}
		}
		out["statusCode"] = resp.StatusCode
		if resp.StatusCode == http.StatusTooManyRequests {return nil,connector.HTTPError("gmail",429)}
 if resp.StatusCode >= 500 {
			lastErr = connector.HTTPError("gmail",resp.StatusCode)
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*350*time.Millisecond){break}
 continue
		}
		if resp.StatusCode >= 300 {
			return nil, connector.HTTPError("gmail",resp.StatusCode)
		}
		return out, nil
	}
	return nil, lastErr
}
func (g *Gmail) Health(ctx context.Context) error {
 local:=*g;g=&local
	g.load()
	if g.token == "" {
		return fmt.Errorf("gmail token not configured")
	}
	return nil
}
