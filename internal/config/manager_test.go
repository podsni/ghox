package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func newTestManager(t *testing.T) (*Manager, string, string) {
	t.Helper()
	root := t.TempDir()
	primary := filepath.Join(root, "ghox", "config.json")
	legacy := filepath.Join(root, "ghe", "config.json")
	return NewManagerWithPaths(primary, legacy), primary, legacy
}

func TestManagerLoadMissingReturnsEmptyConfig(t *testing.T) {
	m, _, _ := newTestManager(t)
	cfg, err := m.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg == nil || len(cfg.Accounts) != 0 {
		t.Fatalf("expected empty config, got %+v", cfg)
	}
}

func TestManagerSaveLoadRoundTripAndPermissions(t *testing.T) {
	m, primary, _ := newTestManager(t)
	cfg := NewAppConfig()
	cfg.Accounts = append(cfg.Accounts, Account{Name: "work", Token: &TokenConfig{Username: "u", Token: "secret"}})

	if err := m.Save(cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := m.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(loaded.Accounts) != 1 || loaded.Accounts[0].Token.Token != "secret" {
		t.Fatalf("round trip mismatch: %+v", loaded)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(primary)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Errorf("config file mode = %o, want 600 (it contains tokens)", perm)
		}
		dirInfo, _ := os.Stat(filepath.Dir(primary))
		if perm := dirInfo.Mode().Perm(); perm&0077 != 0 {
			t.Errorf("config dir mode = %o, want no group/other access", perm)
		}
	}

	entries, _ := os.ReadDir(filepath.Dir(primary))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestManagerSaveOverwritesExisting(t *testing.T) {
	m, _, _ := newTestManager(t)
	first := NewAppConfig()
	first.Accounts = []Account{{Name: "one"}}
	second := NewAppConfig()
	second.Accounts = []Account{{Name: "two"}, {Name: "three"}}

	if err := m.Save(first); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(second); err != nil {
		t.Fatal(err)
	}
	loaded, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Accounts) != 2 {
		t.Errorf("expected 2 accounts after overwrite, got %d", len(loaded.Accounts))
	}
}

func TestManagerSaveNilConfig(t *testing.T) {
	m, _, _ := newTestManager(t)
	if err := m.Save(nil); err == nil {
		t.Error("Save(nil) should return an error")
	}
}

func TestManagerMigratesLegacyConfig(t *testing.T) {
	m, primary, legacy := newTestManager(t)
	if err := os.MkdirAll(filepath.Dir(legacy), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(`{"accounts":[{"name":"old"}]}`), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Accounts) != 1 || cfg.Accounts[0].Name != "old" {
		t.Fatalf("legacy config not loaded: %+v", cfg)
	}
	if _, err := os.Stat(primary); err != nil {
		t.Errorf("legacy config should be migrated to %s: %v", primary, err)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Error("legacy config must be left in place")
	}
}

func TestManagerPrimaryWinsOverLegacy(t *testing.T) {
	m, primary, legacy := newTestManager(t)
	for path, body := range map[string]string{
		primary: `{"accounts":[{"name":"new"}]}`,
		legacy:  `{"accounts":[{"name":"old"}]}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Accounts[0].Name != "new" {
		t.Errorf("primary config must win, got %q", cfg.Accounts[0].Name)
	}
}

func TestManagerCorruptConfigReportsPath(t *testing.T) {
	m, primary, _ := newTestManager(t)
	if err := os.MkdirAll(filepath.Dir(primary), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(primary, []byte("{not json"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := m.Load()
	if err == nil {
		t.Fatal("expected an error for corrupt config")
	}
	if !strings.Contains(err.Error(), primary) {
		t.Errorf("error should mention the broken file, got: %v", err)
	}
}

func TestNewManagerUsesGhoxDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses XDG_CONFIG_HOME")
	}
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("APPDATA", xdg)
	m := NewManager()
	want := filepath.Join(xdg, "ghox", "config.json")
	if m.GetConfigPath() != want {
		t.Errorf("GetConfigPath() = %q, want %q", m.GetConfigPath(), want)
	}
}
