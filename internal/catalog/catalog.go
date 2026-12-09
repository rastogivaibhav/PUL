package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/vaibhav/pul/internal/model"
	"github.com/vaibhav/pul/internal/pack"
)

type AppManifest struct {
	Name            string         `json:"name"`
	DisplayName     string         `json:"display_name"`
	Provider        string         `json:"provider"`
	Version         string         `json:"version"`
	Description     string         `json:"description"`
	Categories      []string       `json:"categories"`
	Visibility      string         `json:"visibility"`
	Active          bool           `json:"active"`
	SecuritySchemes map[string]any `json:"security_schemes"`
	Defaults        map[string]any `json:"default_security_credentials_by_scheme"`
}

type FunctionManifest struct {
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	Tags         []string       `json:"tags"`
	Visibility   string         `json:"visibility"`
	Active       bool           `json:"active"`
	Protocol     string         `json:"protocol"`
	ProtocolData map[string]any `json:"protocol_data"`
	Parameters   map[string]any `json:"parameters"`
	Response     map[string]any `json:"response"`
}

type ProviderManifest struct {
	Provider        string             `json:"provider"`
	DisplayName     string             `json:"displayName"`
	Version         string             `json:"version"`
	Description     string             `json:"description"`
	AuthSchemes     []string           `json:"authSchemes"`
	Operations      []model.Operation  `json:"operations"`
	SourceFunctions []FunctionManifest `json:"-"`
}

func ImportPack(appFile, functionsFile string) (pack.Manifest, error) {
	pm, err := Import(appFile, functionsFile)
	if err != nil {
		return pack.Manifest{}, err
	}
	return ToPackManifest(pm), nil
}

func ToPackManifest(pm ProviderManifest) pack.Manifest {
	ops := make([]pack.OperationSpec, 0, len(pm.SourceFunctions))
	seen := map[string]bool{}
	for _, fn := range pm.SourceFunctions {
		if !fn.Active {
			continue
		}
		op := operationFromFunction(pm.Provider, fn)
		if op.Name == "" || seen[op.Name] {
			continue
		}
		seen[op.Name] = true
		spec := pack.OperationSpec{Operation: op, Maturity: pack.MaturityCatalogImported, Protocol: strings.ToLower(fn.Protocol), Source: "external_catalog"}
		if strings.EqualFold(fn.Protocol, "rest") {
			method, _ := fn.ProtocolData["method"].(string)
			path, _ := fn.ProtocolData["path"].(string)
			serverURL, _ := fn.ProtocolData["server_url"].(string)
			if method != "" && path != "" && serverURL != "" {
				spec.Rest = &pack.RestSpec{Method: strings.ToUpper(method), ServerURL: cleanText(serverURL), Path: path}
				spec.Maturity = pack.MaturityGenericREST
			}
		}
		ops = append(ops, spec)
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].Operation.Name < ops[j].Operation.Name })
	maturity := pack.MaturityCatalogImported
	for _, op := range ops {
		if op.Maturity == pack.MaturityGenericREST {
			maturity = pack.MaturityGenericREST
			break
		}
	}
	return pack.Manifest{SchemaVersion: "pul.integration-pack/v1", Provider: pm.Provider, DisplayName: pm.DisplayName, Version: cleanText(pm.Version), Description: pm.Description, AuthSchemes: pm.AuthSchemes, Maturity: maturity, Operations: ops}
}

func Import(appFile, functionsFile string) (ProviderManifest, error) {
	var app AppManifest
	if err := readJSON(appFile, &app); err != nil {
		return ProviderManifest{}, err
	}
	var fns []FunctionManifest
	if err := readJSON(functionsFile, &fns); err != nil {
		return ProviderManifest{}, err
	}
	provider := canonicalProvider(app.DisplayName, app.Provider, app.Name)
	out := ProviderManifest{
		Provider:        provider,
		DisplayName:     cleanText(firstNonEmpty(app.DisplayName, app.Provider, app.Name)),
		Version:         cleanText(app.Version),
		Description:     cleanText(app.Description),
		AuthSchemes:     authSchemes(app.SecuritySchemes),
		SourceFunctions: fns,
	}
	seen := map[string]bool{}
	for _, fn := range fns {
		if !fn.Active {
			continue
		}
		op := operationFromFunction(provider, fn)
		if op.Name == "" || seen[op.Name] {
			continue
		}
		seen[op.Name] = true
		out.Operations = append(out.Operations, op)
	}
	sort.Slice(out.Operations, func(i, j int) bool { return out.Operations[i].Name < out.Operations[j].Name })
	return out, nil
}

func readJSON(path string, dst any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func authSchemes(in map[string]any) []string {
	out := []string{}
	for k := range in {
		out = append(out, strings.ToLower(k))
	}
	sort.Strings(out)
	return out
}

func operationFromFunction(provider string, fn FunctionManifest) model.Operation {
	provider = canonicalProvider(provider)
	raw := strings.ToLower(fn.Name)
	raw = strings.TrimPrefix(raw, strings.ToUpper(provider)+"__")
	raw = strings.TrimPrefix(raw, provider+"__")
	parts := strings.Split(raw, "__")
	action := sanitizeSegment(parts[len(parts)-1])
	if action == "" {
		action = sanitizeSegment(raw)
	}
	domain := inferDomain(fn, action)
	risk := inferRisk(fn, action)
	approval := model.ApprovalNone
	if risk != model.RiskRead {
		approval = model.ApprovalRequired
	}
	return model.Operation{
		Name:            fmt.Sprintf("%s.%s.%s", domain, provider, action),
		Domain:          domain,
		Provider:        provider,
		Verb:            action,
		Risk:            risk,
		ApprovalDefault: approval,
		Description:     cleanText(fn.Description),
		RequiredInput:   requiredInput(fn.Parameters),
	}
}

var unsafeWords = regexp.MustCompile(`(?i)aci|aipolabs|aipotheosis`)

func cleanText(s string) string {
	s = unsafeWords.ReplaceAllString(s, "PUL")
	s = strings.ReplaceAll(s, "PUL::", "pul-")
	return strings.TrimSpace(s)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return "provider"
}

func canonicalProvider(vals ...string) string {
	v := firstNonEmpty(vals...)
	v = strings.ToLower(v)
	v = strings.ReplaceAll(v, ".", "_")
	return sanitizeSegment(v)
}

func sanitizeSegment(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = unsafeWords.ReplaceAllString(s, "pul")
	repl := regexp.MustCompile(`[^a-z0-9]+`)
	s = repl.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	return s
}

func inferDomain(fn FunctionManifest, action string) string {
	text := strings.ToLower(fn.Name + " " + fn.Description + " " + strings.Join(fn.Tags, " "))
	switch {
	case containsAny(text, "email", "gmail", "mail"):
		return "email"
	case containsAny(text, "issue", "ticket", "jira"):
		return "ticket"
	case containsAny(text, "incident"):
		return "incident"
	case containsAny(text, "repository", "repo", "pull request", "commit", "code"):
		return "repo"
	case containsAny(text, "channel", "message", "chat", "slack", "conversation"):
		return "chat"
	case containsAny(text, "file", "document", "drive", "page"):
		return "doc"
	case containsAny(text, "calendar", "event"):
		return "calendar"
	default:
		if strings.HasPrefix(action, "get") || strings.HasPrefix(action, "list") || strings.HasPrefix(action, "search") {
			return "api"
		}
		return "api"
	}
}

func inferRisk(fn FunctionManifest, action string) model.RiskLevel {
	method := strings.ToUpper(fmt.Sprintf("%v", fn.ProtocolData["method"]))
	text := strings.ToLower(action + " " + fn.Description)
	if method == "GET" || strings.HasPrefix(action, "get") || strings.HasPrefix(action, "list") || strings.HasPrefix(action, "search") {
		if !containsAny(text, "delete", "remove", "send", "create", "update", "write", "transition", "comment", "draft") {
			return model.RiskRead
		}
	}
	switch {
	case method == "DELETE" || containsAny(text, "delete", "remove", "destroy"):
		return model.RiskDestructive
	case containsAny(text, "send", "post", "comment"):
		return model.RiskExternalWrite
	case method == "POST" || method == "PUT" || method == "PATCH" || containsAny(text, "create", "update", "write", "patch", "put", "transition", "draft", "add", "edit"):
		return model.RiskWrite
	default:
		return model.RiskRead
	}
}

func containsAny(s string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

func requiredInput(schema map[string]any) []string {
	var out []string
	if req, ok := schema["required"].([]any); ok {
		for _, v := range req {
			if s, ok := v.(string); ok {
				out = append(out, sanitizeSegment(s))
			}
		}
	}
	props, _ := schema["properties"].(map[string]any)
	for _, section := range []string{"path", "query", "body"} {
		sec, _ := props[section].(map[string]any)
		req, _ := sec["required"].([]any)
		for _, v := range req {
			if s, ok := v.(string); ok {
				out = append(out, sanitizeSegment(s))
			}
		}
	}
	sort.Strings(out)
	dedupe := out[:0]
	last := ""
	for _, v := range out {
		if v != "" && v != last {
			dedupe = append(dedupe, v)
			last = v
		}
	}
	return dedupe
}

func ImportDir(sourceDir, outDir string) ([]pack.Manifest, error) {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, err
	}
	var out []pack.Manifest
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		appFile := filepath.Join(sourceDir, e.Name(), "app.json")
		functionsFile := filepath.Join(sourceDir, e.Name(), "functions.json")
		if _, err := os.Stat(appFile); err != nil {
			continue
		}
		if _, err := os.Stat(functionsFile); err != nil {
			continue
		}
		m, err := ImportPack(appFile, functionsFile)
		if err != nil {
			return out, fmt.Errorf("import %s: %w", e.Name(), err)
		}
		out = append(out, m)
		if outDir != "" {
			path := filepath.Join(outDir, m.Provider, "pul.manifest.json")
			if err := pack.WriteManifest(path, m); err != nil {
				return out, err
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Provider < out[j].Provider })
	return out, nil
}
