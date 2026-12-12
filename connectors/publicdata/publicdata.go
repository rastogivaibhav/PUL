// Package publicdata provides read-only, fixed-origin public data integrations.
package publicdata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/outbound"
	"github.com/vaibhav/pul/internal/secret"
)

type Provider struct {
	name    string
	client  *http.Client
	secrets secret.Store
}

func New(name string, secrets secret.Store) *Provider {
	return &Provider{name: name, secrets: secrets, client: outbound.Client(20*time.Second,"api.beta.ons.gov.uk","environment.data.gov.uk","api.company-information.service.gov.uk")}
}
func (p *Provider) Provider() string { return p.name }
func op(name, provider, desc string, required ...string) model.Operation {
	return model.Operation{Name: name, Domain: "publicdata", Provider: provider, Verb: "get", Risk: model.RiskRead, ApprovalDefault: model.ApprovalNone, Description: desc, RequiredInput: required}
}
func (p *Provider) Operations() []model.Operation {
	switch p.name {
	case "ons":
		return []model.Operation{op("economics.ons.datasets", p.name, "List ONS datasets"), op("economics.ons.dataset", p.name, "Retrieve ONS dataset metadata", "dataset_id")}
	case "environment_agency":
		return []model.Operation{op("environment.ea.latest_readings", p.name, "Retrieve latest flood-monitoring readings for a station", "station_id")}
	case "companies_house":
		return []model.Operation{op("company.companies_house.profile", p.name, "Retrieve registered company profile", "company_number"), op("company.companies_house.search", p.name, "Search registered companies", "query")}
	}
	return nil
}
func (p *Provider) key() (string, error) {
	for _, s := range []secret.Store{p.secrets, secret.EnvStore{Prefix: "PUL_"}} {
		if s == nil {
			continue
		}
		b, ok, err := s.Get("connector/companies_house/api_key")
		if err != nil {
			return "", fmt.Errorf("Companies House secret lookup failed")
		}
		if ok && len(b) > 0 {
			return string(b), nil
		}
	}
	return "",connector.ErrCredentialsMissing
}
func (p *Provider) Health(context.Context) error {
	if p.name == "companies_house" {
		_, err := p.key()
		return err
	}
	return nil
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)
var companyID = regexp.MustCompile(`^[A-Z0-9]{8}$`)

func input(m map[string]any, k string) string { v, _ := m[k].(string); return strings.TrimSpace(v) }
func (p *Provider) Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error) {
 if err:=connector.ValidateRequest(p.Operations(),req);err!=nil{return nil,err}
	// Every operation is bound to a fixed host; arbitrary URLs and headers are not accepted.
	var target string
	var key string
	var err error
	switch p.name {
	case "ons":
		switch req.Operation {
		case "economics.ons.datasets":
			q:=url.Values{"limit":{"10"}};if offset:=input(req.Input,"offset");offset!=""{q.Set("offset",offset)};target="https://api.beta.ons.gov.uk/v1/datasets?"+q.Encode()
		case "economics.ons.dataset":
			id := input(req.Input, "dataset_id")
			if !safeID.MatchString(id) {
				return nil, fmt.Errorf("invalid dataset_id")
			}
			target = "https://api.beta.ons.gov.uk/v1/datasets/" + id
		default:
			return nil, fmt.Errorf("unsupported operation")
		}
	case "environment_agency":
		if req.Operation != "environment.ea.latest_readings" {
			return nil, fmt.Errorf("unsupported operation")
		}
		id := input(req.Input, "station_id")
		if !safeID.MatchString(id) {
			return nil, fmt.Errorf("invalid station_id")
		}
		target = "https://environment.data.gov.uk/flood-monitoring/id/stations/" + id + "/readings?latest&_limit=20"
	case "companies_house":
		switch req.Operation {
		case "company.companies_house.profile":
			id := strings.ToUpper(input(req.Input, "company_number"))
			if !companyID.MatchString(id) {
				return nil, fmt.Errorf("invalid company_number")
			}
			target = "https://api.company-information.service.gov.uk/company/" + id
		case "company.companies_house.search":
			q := input(req.Input, "query")
			if q == "" || len(q) > 200 {
				return nil, fmt.Errorf("invalid query")
			}
			params:=url.Values{"q":{q},"items_per_page":{"10"}};if offset:=input(req.Input,"offset");offset!=""{params.Set("start_index",offset)};target="https://api.company-information.service.gov.uk/search/companies?"+params.Encode()
		default:
			return nil, fmt.Errorf("unsupported operation")
		}
		key, err = p.key()
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported provider")
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot create request")
	}
	r.Header.Set("Accept", "application/json")
	if key != "" {
		r.SetBasicAuth(key, "")
	}
	res, err := p.client.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%s transport failed: %T", p.name, err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil,connector.HTTPError(p.name,res.StatusCode)
	}
	const max = 2 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || len(b) > max {
		return nil, fmt.Errorf("provider response unreadable or exceeds limit")
	}
	var data map[string]any
	if err = json.Unmarshal(b, &data); err != nil || data == nil {
		return nil, fmt.Errorf("invalid provider JSON")
	}
	digest := sha256.Sum256(b)
	out := map[string]any{"provider": p.name, "mode": "live", "statusCode": res.StatusCode, "sourceURL": target, "retrievedAt": time.Now().UTC().Format(time.RFC3339Nano), "responseSha256": hex.EncodeToString(digest[:]), "data": data}
	if id := res.Header.Get("X-Request-ID"); id != "" {
		out["providerRequestId"] = id
	}
	return out, nil
}
