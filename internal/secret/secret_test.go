package secret

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestEncryptedFileStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := NewEncryptedFileStore(filepath.Join(dir, "secrets.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("connector/github/token", []byte("ghp_secret")); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "secrets.json"))
	if bytes.Contains(raw, []byte("ghp_secret")) {
		t.Fatal("secret leaked in plaintext")
	}
	got, ok, err := s.Get("connector/github/token")
	if err != nil || !ok {
		t.Fatalf("get failed ok=%v err=%v", ok, err)
	}
	if string(got) != "ghp_secret" {
		t.Fatalf("got %q", got)
	}
}
