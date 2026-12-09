package pack

import (
	"github.com/vaibhav/pul/internal/model"
	"testing"
)

func TestValidateRejectsWrongProvider(t *testing.T) {
	m := Manifest{SchemaVersion: "pul.integration-pack/v1", Provider: "github", Maturity: MaturityGenericREST, Operations: []OperationSpec{{Operation: model.Operation{Name: "repo.gitlab.search", Provider: "gitlab"}}}}
	if len(Validate(m)) == 0 {
		t.Fatal("expected validation errors")
	}
}

func TestBuildURLWithPathAndQuery(t *testing.T) {
	u, err := buildURL("https://api.example.com", "/repos/{owner}/{repo}", map[string]any{"path": map[string]any{"owner": "vaibhav", "repo": "pul"}, "query": map[string]any{"page": 1}})
	if err != nil {
		t.Fatal(err)
	}
	if u != "https://api.example.com/repos/vaibhav/pul?page=1" {
		t.Fatalf("unexpected url: %s", u)
	}
}
