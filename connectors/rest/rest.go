package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/vaibhav/pul/internal/connector"
	"github.com/vaibhav/pul/internal/model"
	"github.com/vaibhav/pul/internal/secret"
)

type REST struct {
	client     *http.Client
	secrets    secret.Store
	maxRetries int
}

func New(secrets ...secret.Store) *REST {
	var st secret.Store
	if len(secrets) > 0 {
		st = secrets[0]
	}
	return &REST{client: &http.Client{Timeout: 20 * time.Second}, secrets: st, maxRetries: 2}
}
func (r *REST) Provider() string { return "rest" }
func (r *REST) Operations() []model.Operation {
	return []model.Operation{{Name: "api.rest.get", Domain: "api", Provider: "rest", Verb: "get", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone, Description: "Generic REST GET with allowlist guardrails", RequiredInput: []string{"url"}}, {Name: "api.rest.post", Domain: "api", Provider: "rest", Verb: "post", Risk: model.RiskExternalWrite, ApprovalDefault: model.ApprovalRequired, Description: "Generic REST POST with allowlist guardrails", RequiredInput: []string{"url"}}}
}
func (r *REST) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
	if err := connector.Require(req.Input, "url"); err != nil {
		return nil, err
	}
	target := connector.String(req.Input, "url")
	if err := r.allowed(target); err != nil {
		return nil, err
	}
	method := "GET"
	var body []byte
	if req.Operation == "api.rest.post" {
		method = "POST"
		body, _ = json.Marshal(req.Input["body"])
	} else if req.Operation != "api.rest.get" {
		return nil, bad(req.Operation)
	}
	var lastErr error
	retries := r.maxRetries
	if method != "GET" { retries=0 }
	for attempt := 0; attempt <= retries; attempt++ {
		var rdr io.Reader
		if body != nil {
			rdr = bytes.NewReader(body)
		}
		httpReq, err := http.NewRequestWithContext(ctx, method, target, rdr)
		if err != nil {
			return nil, err
		}
		if method == "POST" {
			httpReq.Header.Set("content-type", "application/json")
		}
		if headers, ok := req.Input["headers"].(map[string]any); ok {
			for k, v := range headers {
				if isBlockedHeader(k) {
					continue
				}
				if s, ok := v.(string); ok {
					httpReq.Header.Set(k, s)
				}
			}
		}
		if token := lookup(r.secrets, "rest", "bearer_token"); token != "" && httpReq.Header.Get("authorization") == "" {
			httpReq.Header.Set("authorization", "Bearer "+token)
		}
		client := *r.client
		if method!="GET"{client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
		resp, err := client.Do(httpReq)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()
		out := map[string]any{"statusCode": resp.StatusCode, "body": string(b)}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("rest transient status %d: %s", resp.StatusCode, string(b))
			time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
			continue
		}
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("rest status %d: %s", resp.StatusCode, string(b))
		}
		return out, nil
	}
	return nil, lastErr
}
func (r *REST) allowed(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "https" && os.Getenv("PUL_REST_ALLOW_HTTP") != "true" {
		return fmt.Errorf("api.rest only allows https unless PUL_REST_ALLOW_HTTP=true")
	}
	allow := os.Getenv("PUL_REST_ALLOWLIST")
	if allow == "" {
		return fmt.Errorf("api.rest requires PUL_REST_ALLOWLIST to include target host")
	}
	host := strings.ToLower(u.Hostname())
	for _, part := range strings.Split(allow, ",") {
		p := strings.TrimSpace(strings.ToLower(part))
		if p == host || (strings.HasPrefix(p, "*.") && strings.HasSuffix(host, strings.TrimPrefix(p, "*"))) {
			return nil
		}
	}
	return fmt.Errorf("host %s not in PUL_REST_ALLOWLIST", host)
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
func isBlockedHeader(h string) bool {
	h = strings.ToLower(h)
	return h == "host" || h == "content-length"
}
func (r *REST) Health(ctx context.Context) error {
	if os.Getenv("PUL_REST_ALLOWLIST") == "" {
		return fmt.Errorf("PUL_REST_ALLOWLIST not configured")
	}
	return nil
}
func bad(op string) error { return fmt.Errorf("unsupported operation %s", op) }
