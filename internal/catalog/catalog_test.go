package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vaibhav/pul/internal/model"
)

func TestImportSanitizesLegacyNames(t *testing.T) {
	dir := t.TempDir()
	app := map[string]any{"name": "SLACK", "display_name": "Slack", "provider": "Slack", "version": "1.0", "description": "ACI style Slack app", "security_schemes": map[string]any{"oauth2": map[string]any{}}, "active": true}
	fns := []map[string]any{{"name": "SLACK__CHAT_POST_MESSAGE", "description": "Post a message with ACI user agent", "tags": []string{"chat"}, "active": true, "protocol": "rest", "protocol_data": map[string]any{"method": "POST"}, "parameters": map[string]any{"type": "object", "required": []string{"channel", "text"}}}}
	writeJSON(t, filepath.Join(dir, "app.json"), app)
	writeJSON(t, filepath.Join(dir, "functions.json"), fns)
	got, err := Import(filepath.Join(dir, "app.json"), filepath.Join(dir, "functions.json"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	if strings.Contains(strings.ToLower(string(b)), "aci") || strings.Contains(strings.ToLower(string(b)), "aipolabs") {
		t.Fatalf("legacy naming leaked: %s", string(b))
	}
	if got.Provider != "slack" {
		t.Fatalf("provider = %s", got.Provider)
	}
	if len(got.Operations) != 1 {
		t.Fatalf("ops = %d", len(got.Operations))
	}
	if got.Operations[0].Name != "chat.slack.chat_post_message" {
		t.Fatalf("op = %s", got.Operations[0].Name)
	}
	if got.Operations[0].Risk != model.RiskExternalWrite {
		t.Fatalf("risk = %s", got.Operations[0].Risk)
	}
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, _ := json.Marshal(v)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}
