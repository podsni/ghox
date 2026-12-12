package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreReplacesBinaryFromBackup(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "ghox")
	backup := filepath.Join(dir, "backup", "ghox.backup")
	os.MkdirAll(filepath.Dir(backup), 0755)
	os.WriteFile(bin, []byte("new"), 0755)
	os.WriteFile(backup, []byte("old"), 0755)

	m := &BinaryManager{BinaryPath: bin, BackupPath: backup}
	if err := m.Restore(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(bin); string(data) != "old" {
		t.Errorf("binary = %q after restore", data)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Error("backup should be kept after restore")
	}
	if _, err := os.Stat(bin + ".new"); err == nil {
		t.Error("staging file left behind")
	}
}

func TestAPIBaseURLOverride(t *testing.T) {
	t.Setenv("GHOX_GITHUB_API", "http://127.0.0.1:9/ ")
	if got := NewGitHubClient().BaseURL; got != "http://127.0.0.1:9" {
		t.Errorf("BaseURL = %q", got)
	}
	t.Setenv("GHOX_GITHUB_API", "")
	if got := NewGitHubClient().BaseURL; got != defaultGitHubAPI {
		t.Errorf("BaseURL = %q", got)
	}
}
