package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadTreatsEmptyFileAsEmptyConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	for _, content := range []string{"", "  \n\t"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		m := &Manager{primaryPath: path}
		cfg, err := m.loadFromPath(path)
		if err != nil {
			t.Fatalf("loadFromPath(%q) error: %v", content, err)
		}
		if cfg == nil || cfg.Accounts == nil || len(cfg.Accounts) != 0 {
			t.Errorf("loadFromPath(%q) = %+v", content, cfg)
		}
	}
}

func TestLoadReportsCorruptFileWithHint(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	m := NewManager()
	if err := os.MkdirAll(filepath.Dir(m.primaryPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.primaryPath, []byte(`{"accounts":[{"name":`), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := m.Load()
	if err == nil || !strings.Contains(err.Error(), "config.json.bak") {
		t.Fatalf("Load() error = %v, want a recovery hint", err)
	}
	// The broken file must be left alone
	if data, _ := os.ReadFile(m.primaryPath); string(data) != `{"accounts":[{"name":` {
		t.Errorf("corrupt config was modified: %q", data)
	}
}
