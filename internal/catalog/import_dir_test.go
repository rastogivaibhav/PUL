package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportPackSanitisesExternalNames(t *testing.T) {
	dir := t.TempDir()
	appDir := filepath.Join(dir, "demo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatal(err)
	}
	app := `{"name":"DEMO","display_name":"Demo","provider":"Demo","version":"aipolabs_0.0.1","description":"Powered by ACI","security_schemes":{"api_key":{}},"active":true}`
	fns := `[{"name":"DEMO__GET_THING","description":"ACI function","tags":["thing"],"active":true,"protocol":"rest","protocol_data":{"method":"GET","path":"/thing/{id}","server_url":"https://api.example.com"},"parameters":{}}]`
	os.WriteFile(filepath.Join(appDir, "app.json"), []byte(app), 0644)
	os.WriteFile(filepath.Join(appDir, "functions.json"), []byte(fns), 0644)
	out := filepath.Join(dir, "packs")
	manifests, err := ImportDir(dir, out)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifests) != 1 {
		t.Fatalf("expected 1 manifest, got %d", len(manifests))
	}
	raw, err := os.ReadFile(filepath.Join(out, "demo", "pul.manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "ACI") || strings.Contains(string(raw), "aipolabs") {
		t.Fatalf("external naming leaked: %s", string(raw))
	}
}
