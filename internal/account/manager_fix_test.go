package account

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/podsni/ghox/internal/config"
)

func TestManagerAddRejectsEmptyName(t *testing.T) {
	m := NewManager(config.NewAppConfig())
	for _, name := range []string{"", "   "} {
		if err := m.Add(config.Account{Name: name}); err == nil {
			t.Errorf("Add(%q) should fail", name)
		}
	}
	if err := m.Add(config.Account{Name: "  work  "}); err != nil {
		t.Fatal(err)
	}
	if m.Find("work") == nil {
		t.Error("account name should be stored trimmed")
	}
}

func TestLogActivityIsCapped(t *testing.T) {
	cfg := config.NewAppConfig()
	m := NewManager(cfg)
	for i := 0; i < MaxActivityLogEntries+25; i++ {
		m.LogActivity(config.ActivityLogEntry{Action: "switch", AccountName: "a", RepoPath: strings.Repeat("x", i%3)})
	}
	if len(cfg.ActivityLog) != MaxActivityLogEntries {
		t.Errorf("activity log length = %d, want %d", len(cfg.ActivityLog), MaxActivityLogEntries)
	}
	if cfg.ActivityLog[0].Timestamp == "" {
		t.Error("timestamp should be filled in")
	}
}

func gitAvailable(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func initRepo(t *testing.T, remote string) string {
	t.Helper()
	gitAvailable(t)
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", remote}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func gitConfig(t *testing.T, dir string, key string) string {
	t.Helper()
	cmd := exec.Command("git", "config", "--local", key)
	cmd.Dir = dir
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

func TestSwitchKeepsGitLabSubgroupsInRemote(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo := initRepo(t, "git@gitlab.com:group/sub/repo.git")

	keyPath := filepath.Join(home, ".ssh", "id_test")
	os.MkdirAll(filepath.Dir(keyPath), 0700)
	os.WriteFile(keyPath, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nx\n"), 0600)

	cfg := config.NewAppConfig()
	m := NewManager(cfg)
	m.Add(config.Account{
		Name:        "lab",
		GitUserName: "Jane Doe",
		GitEmail:    "jane@example.com",
		SSH:         &config.SshConfig{KeyPath: keyPath},
		Platform:    &config.PlatformConfig{Type: "gitlab"},
	})

	if err := m.Switch("lab", MethodSSH, repo); err != nil {
		t.Fatalf("Switch() error = %v", err)
	}
	if got := gitConfig(t, repo, "remote.origin.url"); got != "git@gitlab.com:group/sub/repo.git" {
		t.Errorf("remote url = %q (subgroups must be preserved)", got)
	}
	if got := gitConfig(t, repo, "user.name"); got != "Jane Doe" {
		t.Errorf("user.name = %q", got)
	}
	if got := gitConfig(t, repo, "core.sshCommand"); !strings.Contains(got, filepath.ToSlash(keyPath)) {
		t.Errorf("core.sshCommand = %q, want the account key", got)
	}
	// The real host entry must not be rewritten: that would change the key
	// used by every other repository on gitlab.com
	sshConfig, _ := os.ReadFile(filepath.Join(home, ".ssh", "config"))
	if strings.Contains(string(sshConfig), "Host gitlab.com") {
		t.Errorf("per-repo switch rewrote the global host entry:\n%s", sshConfig)
	}
	if len(cfg.ActivityLog) != 1 || cfg.ActivityLog[0].RepoPath != "group/sub/repo" {
		t.Errorf("activity log = %+v", cfg.ActivityLog)
	}
}

func TestSwitchTokenConfiguresRepoNotWorkingDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// GIT_CONFIG_GLOBAL isolates the test from the developer's real ~/.gitconfig
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	repo := initRepo(t, "https://codeberg.org/team/proj.git")

	// The current directory is NOT a git repository
	cwd, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(cwd) })

	cfg := config.NewAppConfig()
	m := NewManager(cfg)
	m.Add(config.Account{
		Name:     "cb",
		Token:    &config.TokenConfig{Username: "alice", Token: "tok"},
		Platform: &config.PlatformConfig{Type: "codeberg"},
	})

	if err := m.Switch("cb", MethodToken, repo); err != nil {
		t.Fatalf("Switch() error = %v", err)
	}
	if got := gitConfig(t, repo, "credential.helper"); !strings.HasPrefix(got, "store --file ") {
		t.Errorf("credential.helper = %q, want store (set in the target repo)", got)
	}
	if got := gitConfig(t, repo, "remote.origin.url"); got != "https://codeberg.org/team/proj.git" {
		t.Errorf("remote url = %q", got)
	}
	creds, _ := os.ReadFile(filepath.Join(home, ".git-credentials"))
	if !strings.Contains(string(creds), "alice:tok@codeberg.org") {
		t.Errorf("credentials must be stored for codeberg.org (not github.com):\n%s", creds)
	}
}
