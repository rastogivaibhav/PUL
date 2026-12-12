package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/vaibhav/pul/internal/connector"
	"github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/outbound"
	"github.com/vaibhav/pul/internal/secret"
)

type Slack struct {
	client     *http.Client
	token      string
	secrets    secret.Store
	baseURL    string
	maxRetries int
	scoped bool
}

func New(secrets ...secret.Store) *Slack {
	var st secret.Store
	if len(secrets) > 0 {
		st = secrets[0]
	}
	return &Slack{client: outbound.Client(20*time.Second,"slack.com"), secrets: st, baseURL: "https://slack.com/api", maxRetries: 2}
}
func NewScoped(token string)*Slack{c:=New();c.token=token;c.scoped=true;return c}
func (s *Slack) VerifyIdentity(ctx context.Context)(string,[]string,error){
 if s.token==""{return "",nil,fmt.Errorf("credential missing")}
 req,err:=http.NewRequestWithContext(ctx,"POST",s.baseURL+"/auth.test",nil);if err!=nil{return "",nil,fmt.Errorf("identity request invalid")}
 req.Header.Set("Authorization","Bearer "+s.token)
 client:=*s.client;client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 resp,err:=client.Do(req);if err!=nil{return "",nil,fmt.Errorf("identity request failed")};defer resp.Body.Close()
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,64<<10+1));if err!=nil||len(raw)>64<<10||resp.StatusCode!=200{return "",nil,fmt.Errorf("identity verification rejected")}
 var data struct{OK bool `json:"ok"`;Team string `json:"team_id"`;User string `json:"user_id"`;Bot string `json:"bot_id"`}
 if err:=json.Unmarshal(raw,&data);err!=nil||!data.OK||data.Team==""||data.User==""{return "",nil,fmt.Errorf("Slack identity unavailable")}
 return data.Team+":"+data.User+":"+data.Bot,strings.FieldsFunc(resp.Header.Get("X-OAuth-Scopes"),func(c rune)bool{return c==','||c==' '}),nil
}
func (s *Slack) Provider() string { return "slack" }
func (s *Slack) Operations() []model.Operation {
	return []model.Operation{
 {Name:"chat.slack.auth_test",Domain:"chat",Provider:"slack",Verb:"auth_test",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone,Description:"Verify Slack workspace identity (no message or channel reads)"},
		{Name: "chat.slack.post_message", Domain: "chat", Provider: "slack", Verb: "post_message", Risk: model.RiskExternalWrite, ApprovalDefault: model.ApprovalRequired, Description: "Post Slack message", RequiredInput: []string{"channel", "text"}},
		{Name: "chat.slack.create_channel", Domain: "chat", Provider: "slack", Verb: "create_channel", Risk: model.RiskAdmin, ApprovalDefault: model.ApprovalAlways, Description: "Create Slack channel", RequiredInput: []string{"name"}},
	}
}
func (s *Slack) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
 local:=*s;s=&local
 if err:=connector.ValidateRequest(s.Operations(),req);err!=nil{return nil,err}
	if err := connector.MustMatch(req, "chat.slack."); err != nil {
		return nil, err
	}
	if s.token == ""&&!s.scoped {
		s.token = s.lookup("token")
	}
	if s.token==""&&s.scoped{return nil,connector.ErrCredentialsMissing}
	if s.token == "" {
 if req.Mode=="live"{return nil,connector.ErrCredentialsMissing}
		return map[string]any{"provider": "slack", "operation": req.Operation, "mode": "dry_run", "message": "set connector/slack/token secret or PUL_CONNECTOR_SLACK_TOKEN for live Slack calls"}, nil
	}
	switch req.Operation {
 case "chat.slack.auth_test":return s.api(ctx,"auth.test",map[string]any{})
	case "chat.slack.post_message":
		if err := connector.Require(req.Input, "channel", "text"); err != nil {
			return nil, err
		}
		return s.api(ctx, "chat.postMessage", map[string]any{"channel": connector.String(req.Input, "channel"), "text": connector.String(req.Input, "text")})
	case "chat.slack.create_channel":
		if err := connector.Require(req.Input, "name"); err != nil {
			return nil, err
		}
		return s.api(ctx, "conversations.create", map[string]any{"name": connector.String(req.Input, "name")})
	default:
		return nil, fmt.Errorf("unsupported operation %s", req.Operation)
	}
}
func (s *Slack) lookup(name string) string {
	if s.secrets != nil {
		if b, ok, err := s.secrets.Get("connector/slack/" + name); err == nil && ok {
			return string(b)
		}
	}
	env := secret.EnvStore{Prefix: "PUL_"}
	if b, ok, _ := env.Get("connector/slack/" + name); ok {
		return string(b)
	}
	return ""
}
func (s *Slack) api(ctx context.Context, method string, payload map[string]any) (map[string]any, error) {
	b, _ := json.Marshal(payload)
	var lastErr error
	retries := 0
	for attempt := 0; attempt <= retries; attempt++ {
		r, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/"+method, bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		r.Header.Set("authorization", "Bearer "+s.token)
		r.Header.Set("content-type", "application/json")
		client := *s.client
		client.CheckRedirect = func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
		resp, err := client.Do(r)
		if err != nil {
			lastErr = connector.TransportError("slack")
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*250*time.Millisecond){break}
 continue
		}
		raw,readErr := outbound.ReadBounded(resp.Body,128*1024)
 _=resp.Body.Close();if readErr!=nil{return nil,readErr}
		var out map[string]any
		decodeErr := json.Unmarshal(raw, &out)
 if resp.StatusCode>=200&&resp.StatusCode<300&&(decodeErr!=nil||out==nil){return nil,connector.MalformedResponse("slack",resp.StatusCode)}
		if out == nil {
			out = map[string]any{}
		}
		out["statusCode"] = resp.StatusCode
		if resp.StatusCode == http.StatusTooManyRequests {return nil,connector.HTTPError("slack",429)}
 if resp.StatusCode >= 500 {
			lastErr = connector.HTTPError("slack",resp.StatusCode)
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*300*time.Millisecond){break}
 continue
		}
		if resp.StatusCode >= 300 {
			return nil, connector.HTTPError("slack",resp.StatusCode)
		}
		if ok, _ := out["ok"].(bool); !ok {
			switch out["error"]{case "invalid_auth","not_authed","token_revoked","account_inactive":return nil,connector.HTTPError("slack",401);case "missing_scope","no_permission","restricted_action":return nil,connector.HTTPError("slack",403);case "ratelimited":return nil,connector.HTTPError("slack",429)}
 return nil,fmt.Errorf("slack API rejected request")
		}
		return out, nil
	}
	return nil, lastErr
}
func (s *Slack) Health(ctx context.Context) error {
 local:=*s;s=&local
	if s.token == ""&&!s.scoped {
		s.token = s.lookup("token")
	}
	if s.token == "" {
		return fmt.Errorf("slack token not configured")
	}
	return nil
}
