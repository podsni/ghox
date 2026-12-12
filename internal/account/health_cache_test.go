package account

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/podsni/ghox/internal/config"
)

func TestHealthUsesLastConnectionTest(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "id_test")
	os.WriteFile(key, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nx\n-----END OPENSSH PRIVATE KEY-----\n"), 0600)
	acc := config.Account{Name: "a", SSH: &config.SshConfig{KeyPath: key}}

	failed := false
	got := FormatHealthDisplay(GetAccountHealth(acc, &config.HealthStatus{AccountName: "a", SshValid: &failed}))
	if !strings.Contains(got, "SSH:"+HealthInvalid) {
		t.Errorf("failed connection test shown as %q", got)
	}

	// A missing key file is reported even if the last test passed
	ok := true
	acc.SSH.KeyPath = filepath.Join(dir, "missing")
	got = FormatHealthDisplay(GetAccountHealth(acc, &config.HealthStatus{AccountName: "a", SshValid: &ok}))
	if strings.Contains(got, "SSH:"+HealthValid) {
		t.Errorf("missing key shown as healthy: %q", got)
	}
}
