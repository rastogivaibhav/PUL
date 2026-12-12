package pack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vaibhav/pul/internal/model"
)

const (
	MaturityCatalogImported     = "L0_catalog_imported"
	MaturityGenericREST         = "L1_generic_rest"
	MaturityAuthBound           = "L2_auth_bound"
	MaturityTypedConnector      = "L3_typed_connector"
	MaturityProductionCertified = "L4_production_certified"
)

type RestSpec struct {
	Method    string `json:"method"`
	ServerURL string `json:"serverUrl"`
	Path      string `json:"path"`
}

type OperationSpec struct {
	Operation model.Operation `json:"operation"`
	Maturity  string          `json:"maturity"`
	Protocol  string          `json:"protocol,omitempty"`
	Rest      *RestSpec       `json:"rest,omitempty"`
	Source    string          `json:"source,omitempty"`
}

type Manifest struct {
	SchemaVersion string          `json:"schemaVersion"`
	Provider      string          `json:"provider"`
	DisplayName   string          `json:"displayName"`
	Version       string          `json:"version,omitempty"`
	Description   string          `json:"description,omitempty"`
	AuthSchemes   []string        `json:"authSchemes,omitempty"`
	Maturity      string          `json:"maturity"`
	Operations    []OperationSpec `json:"operations"`
}

func Validate(m Manifest) []string {
	var errs []string
	if strings.TrimSpace(m.Provider) == "" {
		errs = append(errs, "provider is required")
	}
	seen := map[string]bool{}
	for i, op := range m.Operations {
		name := op.Operation.Name
		if name == "" {
			errs = append(errs, fmt.Sprintf("operations[%d].operation.name is required", i))
			continue
		}
		if seen[name] {
			errs = append(errs, "duplicate operation: "+name)
		}
		seen[name] = true
		if op.Operation.Provider != "" && op.Operation.Provider != m.Provider {
			errs = append(errs, fmt.Sprintf("operation %s provider %s does not match manifest provider %s", name, op.Operation.Provider, m.Provider))
		}
		parts := strings.Split(name, ".")
		if len(parts) != 3 {
			errs = append(errs, "operation must follow <domain>.<provider>.<verb>: "+name)
		}
		if op.Protocol == "rest" {
			if op.Rest == nil {
				errs = append(errs, "rest operation missing rest spec: "+name)
			} else {
				if op.Rest.Method == "" {
					errs = append(errs, "rest operation missing method: "+name)
				}
				if op.Rest.ServerURL == "" {
					errs = append(errs, "rest operation missing serverUrl: "+name)
				}
				if op.Rest.Path == "" {
					errs = append(errs, "rest operation missing path: "+name)
				}
			}
		}
	}
	return errs
}

func WriteManifest(path string, m Manifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0644)
}

func ReadManifest(path string) (Manifest, error) {
	var m Manifest
	b, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, &m)
}

func LoadDir(root string) ([]Manifest, error) {
	var out []Manifest
	if root == "" {
		return out, nil
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Base(path) == "pul.manifest.json" {
			m, err := ReadManifest(path)
			if err != nil {
				return err
			}
			out = append(out, m)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Provider < out[j].Provider })
	return out, err
}

type PackConnector struct {
	manifest Manifest
	client   *http.Client
	byName   map[string]OperationSpec
}

func NewConnector(m Manifest) *PackConnector {
	by := map[string]OperationSpec{}
	for _, op := range m.Operations {
		by[op.Operation.Name] = op
	}
	return &PackConnector{manifest: m, client: &http.Client{Timeout: 30 * time.Second}, byName: by}
}

func (p *PackConnector) Provider() string { return p.manifest.Provider }
func (p *PackConnector) Operations() []model.Operation {
	out := make([]model.Operation, 0, len(p.manifest.Operations))
	for _, op := range p.manifest.Operations {
		out = append(out, op.Operation)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func (p *PackConnector) Health(ctx context.Context) error { return nil }
func (p *PackConnector) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
	spec, ok := p.byName[req.Operation]
	if !ok {
		return nil, fmt.Errorf("operation %s not found in pack %s", req.Operation, p.manifest.Provider)
	}
	if spec.Protocol != "rest" || spec.Rest == nil {
		return map[string]any{"provider": p.manifest.Provider, "operation": req.Operation, "mode": "catalog_only", "maturity": spec.Maturity, "message": "operation imported as catalogue metadata; add REST spec or typed connector for live execution"}, nil
	}
	return p.executeREST(ctx, spec, req)
}

func (p *PackConnector) executeREST(ctx context.Context, spec OperationSpec, req model.ExecutionRequest) (map[string]any, error) {
	r := spec.Rest
	method := strings.ToUpper(r.Method)
	endpoint, err := buildURL(r.ServerURL, r.Path, req.Input)
	if err != nil {
		return nil, err
	}
	var body io.Reader
	if method != "GET" && method != "HEAD" {
		b, _ := json.Marshal(getMap(req.Input, "body"))
		body = bytes.NewReader(b)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	applyHeaders(httpReq, req.Input)
	token := providerToken(p.manifest.Provider)
	if token != "" && httpReq.Header.Get("authorization") == "" {
		httpReq.Header.Set("authorization", "Bearer "+token)
	}
	if body != nil && httpReq.Header.Get("content-type") == "" {
		httpReq.Header.Set("content-type", "application/json")
	}
	if requiresAuth(p.manifest) && token == "" {
		return map[string]any{"provider": p.manifest.Provider, "operation": req.Operation, "mode": "dry_run", "maturity": spec.Maturity, "message": "set " + tokenEnvName(p.manifest.Provider) + " for live pack execution", "url": endpoint, "method": method}, nil
	}
	client := *p.client
	client.CheckRedirect = func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	var out any
	_ = json.Unmarshal(raw, &out)
	result := map[string]any{"statusCode": resp.StatusCode, "body": string(raw)}
	if out != nil {
		result["json"] = out
	}
	if resp.StatusCode >= 300 {
		return result, fmt.Errorf("pack rest status %d: %s", resp.StatusCode, string(raw))
	}
	return result, nil
}

func buildURL(serverURL, path string, input map[string]any) (string, error) {
	pathParams := getMap(input, "path")
	for k, v := range pathParams {
		path = strings.ReplaceAll(path, "{"+k+"}", url.PathEscape(fmt.Sprintf("%v", v)))
	}
	if strings.Contains(path, "{") {
		return "", fmt.Errorf("missing path parameter for %s", path)
	}
	u, err := url.Parse(strings.TrimRight(serverURL, "/") + path)
	if err != nil {
		return "", err
	}
	q := u.Query()
	for k, v := range getMap(input, "query") {
		q.Set(k, fmt.Sprintf("%v", v))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func applyHeaders(r *http.Request, input map[string]any) {
	for k, v := range getMap(input, "header") {
		ks := strings.ToLower(k)
		if ks == "authorization" || ks == "cookie" {
			continue
		}
		r.Header.Set(k, fmt.Sprintf("%v", v))
	}
}

func getMap(input map[string]any, key string) map[string]any {
	out := map[string]any{}
	if input == nil {
		return out
	}
	if m, ok := input[key].(map[string]any); ok {
		return m
	}
	if m, ok := input[key].(map[string]string); ok {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}
func tokenEnvName(provider string) string {
	return "PUL_" + strings.ToUpper(strings.ReplaceAll(provider, "-", "_")) + "_TOKEN"
}
func providerToken(provider string) string { return os.Getenv(tokenEnvName(provider)) }
func requiresAuth(m Manifest) bool         { return len(m.AuthSchemes) > 0 }
