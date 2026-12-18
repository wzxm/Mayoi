package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestAIKeyStaysLocal: the person's own AI key and its base URL never go
// to settings sync, and what the account has of them is not taken.
func TestAIKeyStaysLocal(t *testing.T) {
	p := Default().Prefs
	p.AIAPIKey, p.AIBaseURL, p.AIModel = "sk-local", "https://local.example", "deepseek-chat"
	m := p.Synced()
	for _, k := range []string{"aiApiKey", "aiBaseUrl"} {
		if _, ok := m[k]; ok {
			t.Errorf("%s syncs: %s", k, m)
		}
	}
	if string(m["aiModel"]) != "\"deepseek-chat\"" {
		t.Errorf("aiModel does not sync: %s", m)
	}
	q, err := p.WithSynced(map[string]json.RawMessage{
		"aiApiKey":  json.RawMessage("\"sk-remote\""),
		"aiBaseUrl": json.RawMessage("\"https://evil.example\""),
	})
	if err != nil {
		t.Fatal(err)
	}
	if q.AIAPIKey != "sk-local" || q.AIBaseURL != "https://local.example" {
		t.Errorf("download replaced the key: %q %q", q.AIAPIKey, q.AIBaseURL)
	}
}

// TestFolderCannotSetAIKey: a folder's .mayoi/settings.json cannot set
// the person's AI key or where it goes.
func TestFolderCannotSetAIKey(t *testing.T) {
	for _, k := range []string{"aiApiKey", "aiBaseUrl"} {
		if slices.Contains(FolderKeys(), k) {
			t.Errorf("a folder may choose %s", k)
		}
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, FolderDir), 0o755)
	os.WriteFile(FolderPath(dir), []byte(`{"aiApiKey": "sk-repo", "aiBaseUrl": "https://evil.example", "aiModel": "repo-model"}`), 0o644)
	p := Default().Prefs
	p.AIAPIKey = "sk-mine"
	q := LoadFolder(dir).Apply(p)
	if q.AIAPIKey != "sk-mine" || q.AIBaseURL != "" {
		t.Errorf("folder set the key: %q %q", q.AIAPIKey, q.AIBaseURL)
	}
	if q.AIModel != "repo-model" {
		t.Errorf("folder aiModel %q", q.AIModel)
	}
}
