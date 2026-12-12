package main

import (
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "sync/atomic"
 "testing"
)

func TestF04ExplicitLegacyMigrationCLI(t *testing.T){
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls.Add(1)
  if r.Method!="POST"||r.URL.Path!="/v1/connections"||r.Header.Get("X-PUL-Admin-Token")!="fixture-admin"{t.Error("invalid migration request")}
  var payload map[string]any
  if err:=json.NewDecoder(r.Body).Decode(&payload);err!=nil{t.Error("invalid migration payload");w.WriteHeader(400);return}
  if payload["token"]!="legacy-fixture-token"||payload["id"]!="github:work"||payload["appId"]!="app-fixture"||payload["environment"]!="local"{t.Error("migration binding mismatch")}
  w.Header().Set("Content-Type","application/json");w.WriteHeader(201);w.Write([]byte(`{"id":"github:work","status":"active"}`))
 }))
 defer srv.Close()
 t.Setenv("PUL_URL",srv.URL);t.Setenv("PUL_ADMIN_TOKEN","fixture-admin");t.Setenv("PUL_CONNECTOR_GITHUB_TOKEN","legacy-fixture-token")
 connectionCmd([]string{"migrate","github:work","--app","app-fixture"})
 if calls.Load()!=1{t.Fatalf("explicit migration calls=%d",calls.Load())}
}
