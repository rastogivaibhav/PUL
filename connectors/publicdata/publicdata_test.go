package publicdata

import (
	"context"
	"github.com/vaibhav/pul/internal/model"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestTypedProviderCalls(t *testing.T) {
	t.Setenv("PUL_CONNECTOR_COMPANIES_HOUSE_API_KEY", "test-only-key")
	cases := []struct {
		provider, op, host, path string
		input                    map[string]any
		auth                     bool
	}{
		{"ons", "economics.ons.datasets", "api.beta.ons.gov.uk", "/v1/datasets", nil, false},
		{"ons", "economics.ons.dataset", "api.beta.ons.gov.uk", "/v1/datasets/cpih01", map[string]any{"dataset_id": "cpih01"}, false},
		{"environment_agency", "environment.ea.latest_readings", "environment.data.gov.uk", "/flood-monitoring/id/stations/2200TH/readings", map[string]any{"station_id": "2200TH"}, false},
		{"companies_house", "company.companies_house.profile", "api.company-information.service.gov.uk", "/company/12345678", map[string]any{"company_number": "12345678"}, true},
		{"companies_house", "company.companies_house.search", "api.company-information.service.gov.uk", "/search/companies", map[string]any{"query": "A & B"}, true},
	}
	for _, c := range cases {
		t.Run(c.op, func(t *testing.T) {
			p := New(c.provider, nil)
			p.client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != c.host || r.URL.Path != c.path {
					t.Fatalf("unexpected request: %s", r.URL)
				}
				u, pw, ok := r.BasicAuth()
				if ok != c.auth || (ok && (u != "test-only-key" || pw != "")) {
					t.Fatal("incorrect auth")
				}
				if c.op == "company.companies_house.search" && r.URL.Query().Get("q") != "A & B" {
					t.Fatal("query escaping failed")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"items":[]}`)), Header: http.Header{"X-Request-Id": []string{"fixture-id"}}}, nil
			})
			out, err := p.Execute(context.Background(), model.ExecutionRequest{Operation: c.op, Input: c.input})
			if err != nil || out["mode"] != "live" || len(out["responseSha256"].(string)) != 64 {
				t.Fatalf("unexpected response: %v %v", out, err)
			}
		})
	}
}
func TestRejectInvalidOrMissingCredential(t *testing.T) {
	t.Setenv("PUL_CONNECTOR_COMPANIES_HOUSE_API_KEY", "")
	p := New("companies_house", nil)
	p.client.Transport = roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network request"); return nil, nil })
	for _, input := range []map[string]any{{"company_number": "../../x"}, {"company_number": "12345678"}} {
		if _, err := p.Execute(context.Background(), model.ExecutionRequest{Operation: "company.companies_house.profile", Input: input}); err == nil {
			t.Fatal("expected error")
		}
	}
}
func TestProviderFailureNeverReturnsSuccess(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
	}{{302, `{}`}, {429, `{}`}, {503, `{}`}, {200, `not json`}} {
		p := New("ons", nil)
		p.client.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
		})
		if out, err := p.Execute(context.Background(), model.ExecutionRequest{Operation: "economics.ons.datasets"}); err == nil || out != nil {
			t.Fatalf("false success %d", tc.code)
		}
	}
}
