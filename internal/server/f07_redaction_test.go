package server

import (
 "strings"
 "testing"
)

func TestF07T01ProviderOutputNeverBecomesReceiptSummary(t *testing.T){
 out:=map[string]any{"access_token":"fixture-secret-abc","nested":map[string]any{"email":"fixture@example.invalid"},"statusCode":200,"body":"fixture-sensitive-response"}
 got:=summary(out)
 for _,secret:=range []string{"fixture-secret-abc","fixture@example.invalid","fixture-sensitive-response"}{if strings.Contains(got,secret){t.Fatal("provider data leaked into receipt summary")}}
}
func TestF07T01ProviderDigestMetadataIsNotTrusted(t *testing.T){
 out:=map[string]any{"responseSha256":"fixture-secret-abc","provider":"fixture@example.invalid","retrievedAt":"fixture-sensitive-response","statusCode":200}
 got:=summary(out)
 if strings.Contains(got,"fixture-"){t.Fatal("provider metadata leaked into receipt summary")}
}
