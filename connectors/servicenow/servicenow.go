package servicenow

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

type ServiceNow struct {
	client           *http.Client
	base, user, pass string
	secrets          secret.Store
	maxRetries       int
}

func New(secrets ...secret.Store) *ServiceNow {
	var st secret.Store
	if len(secrets) > 0 {
		st = secrets[0]
	}
	return &ServiceNow{secrets: st, maxRetries: 2}
}
func (s *ServiceNow) Provider() string { return "servicenow" }
func (s *ServiceNow) Operations() []model.Operation {
	return []model.Operation{{Name: "ticket.servicenow.search", Domain: "ticket", Provider: "servicenow", Verb: "search", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone, Description: "Search ServiceNow tickets", RequiredInput: []string{"query"}}, {Name: "ticket.servicenow.create", Domain: "ticket", Provider: "servicenow", Verb: "create", Risk: model.RiskWrite, ApprovalDefault: model.ApprovalRequired, Description: "Create ServiceNow ticket", RequiredInput: []string{"short_description"}}, {Name: "ticket.servicenow.update", Domain: "ticket", Provider: "servicenow", Verb: "update", Risk: model.RiskExternalWrite, ApprovalDefault: model.ApprovalRequired, Description: "Update ServiceNow ticket", RequiredInput: []string{"sys_id"}}, {Name: "incident.servicenow.create", Domain: "incident", Provider: "servicenow", Verb: "create", Risk: model.RiskExternalWrite, ApprovalDefault: model.ApprovalRequired, Description: "Create ServiceNow incident", RequiredInput: []string{"short_description"}}, {Name: "incident.servicenow.update", Domain: "incident", Provider: "servicenow", Verb: "update", Risk: model.RiskExternalWrite, ApprovalDefault: model.ApprovalRequired, Description: "Update ServiceNow incident", RequiredInput: []string{"sys_id"}}}
}
func (s *ServiceNow) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
 local:=*s;s=&local
 if err:=connector.ValidateRequest(s.Operations(),req);err!=nil{return nil,err}
	if !(strings.HasPrefix(req.Operation, "ticket.servicenow.") || strings.HasPrefix(req.Operation, "incident.servicenow.")) {
		return nil, fmt.Errorf("operation %s not handled by servicenow", req.Operation)
	}
	s.load()
	if s.base == "" || s.user == "" || s.pass == "" {
 if req.Mode=="live"{return nil,connector.ErrCredentialsMissing}
		return map[string]any{"provider": "servicenow", "operation": req.Operation, "mode": "dry_run", "message": "set connector/servicenow/base_url,user,password encrypted secrets for live ServiceNow calls"}, nil
	}
	table := "incident"
	if strings.HasPrefix(req.Operation, "ticket.servicenow.") {
		table = "task"
	}
	switch {
	case strings.HasSuffix(req.Operation, ".search"):
		if err := connector.Require(req.Input, "query"); err != nil {
			return nil, err
		}
		q:=url.Values{"sysparm_query":{connector.String(req.Input,"query")},"sysparm_limit":{"20"}};if offset:=connector.String(req.Input,"offset");offset!=""{q.Set("sysparm_offset",offset)}
 return s.api(ctx,"GET","/api/now/table/"+table+"?"+q.Encode(),nil)
	case strings.HasSuffix(req.Operation, ".create"):
		if err := connector.Require(req.Input, "short_description"); err != nil {
			return nil, err
		}
		return s.api(ctx, "POST", "/api/now/table/"+table, req.Input)
	case strings.HasSuffix(req.Operation, ".update"):
		if err := connector.Require(req.Input, "sys_id"); err != nil {
			return nil, err
		}
		sysID := connector.String(req.Input, "sys_id")
		payload := map[string]any{}
		for k, v := range req.Input {
			if k != "sys_id" {
				payload[k] = v
			}
		}
		return s.api(ctx, "PATCH", "/api/now/table/"+table+"/"+url.PathEscape(sysID), payload)
	default:
		return nil, fmt.Errorf("unsupported operation %s", req.Operation)
	}
}
func (s *ServiceNow) load() {
	if s.base == "" {
		s.base = strings.TrimRight(lookup(s.secrets, "servicenow", "base_url"), "/")
	}
	if s.user == "" {
		s.user = lookup(s.secrets, "servicenow", "user")
	}
	if s.pass == "" {
		s.pass = lookup(s.secrets, "servicenow", "password")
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
func (s *ServiceNow) api(ctx context.Context, method, path string, payload any) (map[string]any, error) {
	var body []byte
	if payload != nil {
		body, _ = json.Marshal(payload)
	}
	var lastErr error
	retries := s.maxRetries
	if method != "GET" { retries=0 }
	for attempt := 0; attempt <= retries; attempt++ {
		var rdr io.Reader
		if body != nil {
			rdr = bytes.NewReader(body)
		}
		r, err := http.NewRequestWithContext(ctx, method, s.base+path, rdr)
		if err != nil {
			return nil, err
		}
		r.Header.Set("authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(s.user+":"+s.pass)))
		r.Header.Set("accept", "application/json")
		if payload != nil {
			r.Header.Set("content-type", "application/json")
		}
		host,err:=outbound.Host(s.base);if err!=nil{return nil,err}
  configured,err:=url.Parse(s.base);if err!=nil||configured.RawQuery!=""||configured.Path!=""&&configured.Path!="/"{return nil,fmt.Errorf("provider base URL must be an HTTPS origin")}
  baseClient:=s.client;if baseClient==nil{baseClient=outbound.Client(25*time.Second,host)}
  client:=*baseClient
		client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
		resp, err := client.Do(r)
		if err != nil {
			lastErr = connector.TransportError("servicenow")
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*250*time.Millisecond){break}
 continue
		}
		raw,readErr := outbound.ReadBounded(resp.Body,256*1024)
 _=resp.Body.Close();if readErr!=nil{return nil,readErr}
		var out map[string]any
		decodeErr := json.Unmarshal(raw, &out)
 if resp.StatusCode>=200&&resp.StatusCode<300&&(decodeErr!=nil||out==nil){return nil,fmt.Errorf("invalid provider JSON response")}
		if out == nil {
			out = map[string]any{"body": string(raw)}
		}
		out["statusCode"] = resp.StatusCode
		if resp.StatusCode == http.StatusTooManyRequests {return nil,connector.HTTPError("servicenow",429)}
 if resp.StatusCode >= 500 {
			lastErr = connector.HTTPError("servicenow",resp.StatusCode)
			if !connector.WaitRetry(ctx,attempt,retries,time.Duration(attempt+1)*350*time.Millisecond){break}
 continue
		}
		if resp.StatusCode >= 300 {
			return nil, connector.HTTPError("servicenow",resp.StatusCode)
		}
		return out, nil
	}
	return nil, lastErr
}
func (s *ServiceNow) Health(ctx context.Context) error {
 local:=*s;s=&local
	s.load()
	if s.base == "" || s.user == "" || s.pass == "" {
		return fmt.Errorf("servicenow credentials not configured")
	}
	return nil
}
