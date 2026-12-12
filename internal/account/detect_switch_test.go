package account

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/podsni/ghox/internal/config"
)

// isolatedHome points HOME and global git config at a temp dir
func isolatedHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return home
}

func writeKey(t *testing.T, home, name string) string {
	t.Helper()
	p := filepath.Join(home, ".ssh", name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nx\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func twoGitHubAccounts(home string, t *testing.T) (*config.AppConfig, *Manager) {
	cfg := config.NewAppConfig()
	m := NewManager(cfg)
	for _, a := range []config.Account{
		{Name: "work", GitUserName: "Work", GitEmail: "work@corp.com", SSH: &config.SshConfig{KeyPath: writeKey(t, home, "id_work")}},
		{Name: "personal", GitUserName: "Me", GitEmail: "me@home.io", SSH: &config.SshConfig{KeyPath: writeKey(t, home, "id_personal")}},
	} {
		if err := m.Add(a); err != nil {
			t.Fatal(err)
		}
	}
	return cfg, m
}

func TestDetectActiveAfterSwitch(t *testing.T) {
	home := isolatedHome(t)
	repo := initRepo(t, "git@github.com:me/app.git")
	_, m := twoGitHubAccounts(home, t)

	for _, name := range []string{"work", "personal"} {
		if err := m.Switch(name, MethodSSH, repo); err != nil {
			t.Fatalf("Switch(%s): %v", name, err)
		}
		score, err := m.DetectActiveWithScore(repo)
		if err != nil {
			t.Fatal(err)
		}
		if score == nil || score.AccountName != name || score.Ambiguous {
			t.Fatalf("after switching to %s detected %+v", name, score)
		}
		if score.Score < MinConfidenceScore {
			t.Errorf("score %d below threshold", score.Score)
		}
	}
}

func TestDetectNothingForUnrelatedRepo(t *testing.T) {
	home := isolatedHome(t)
	repo := initRepo(t, "git@github.com:someone/else.git")
	_, m := twoGitHubAccounts(home, t)

	// Only the platform matches: that alone must not count as active
	score, _ := m.DetectActiveWithScore(repo)
	if score != nil && score.Score >= MinConfidenceScore {
		t.Errorf("unrelated repo detected as %+v", score)
	}
	if name, _ := m.DetectActive(repo); name != "" {
		t.Errorf("DetectActive = %q, want none", name)
	}
}

func TestSwitchUnsetsIdentityTheAccountLacks(t *testing.T) {
	home := isolatedHome(t)
	repo := initRepo(t, "https://codeberg.org/team/proj.git")
	cfg := config.NewAppConfig()
	m := NewManager(cfg)
	m.Add(config.Account{Name: "full", GitUserName: "Full", GitEmail: "full@x.io", Token: &config.TokenConfig{Username: "full", Token: "a"}, Platform: &config.PlatformConfig{Type: "codeberg"}})
	m.Add(config.Account{Name: "bare", Token: &config.TokenConfig{Username: "bare", Token: "b"}, Platform: &config.PlatformConfig{Type: "codeberg"}})
	_ = home

	if err := m.Switch("full", MethodToken, repo); err != nil {
		t.Fatal(err)
	}
	if got := gitConfig(t, repo, "user.email"); got != "full@x.io" {
		t.Fatalf("user.email = %q", got)
	}
	if err := m.Switch("bare", MethodToken, repo); err != nil {
		t.Fatal(err)
	}
	if got := gitConfig(t, repo, "user.email"); got != "" {
		t.Errorf("previous account's email kept: %q", got)
	}
}

func TestSwitchTokenClearsPinnedSSHKey(t *testing.T) {
	home := isolatedHome(t)
	repo := initRepo(t, "git@github.com:me/app.git")
	cfg := config.NewAppConfig()
	m := NewManager(cfg)
	m.Add(config.Account{Name: "both", GitEmail: "b@x.io", SSH: &config.SshConfig{KeyPath: writeKey(t, home, "id_both")}, Token: &config.TokenConfig{Username: "b", Token: "t"}})

	if err := m.Switch("both", MethodSSH, repo); err != nil {
		t.Fatal(err)
	}
	if gitConfig(t, repo, "core.sshCommand") == "" {
		t.Fatal("ssh switch should pin the key")
	}
	if err := m.Switch("both", MethodToken, repo); err != nil {
		t.Fatal(err)
	}
	if got := gitConfig(t, repo, "core.sshCommand"); got != "" {
		t.Errorf("token switch left core.sshCommand = %q", got)
	}
	if got := gitConfig(t, repo, "remote.origin.url"); got != "https://github.com/me/app.git" {
		t.Errorf("remote = %q", got)
	}
}

func TestSwitchSSHRequiresExistingKey(t *testing.T) {
	home := isolatedHome(t)
	repo := initRepo(t, "git@github.com:me/app.git")
	m := NewManager(config.NewAppConfig())
	m.Add(config.Account{Name: "nokey", SSH: &config.SshConfig{KeyPath: filepath.Join(home, ".ssh", "missing")}})
	if err := m.Switch("nokey", MethodSSH, repo); err == nil {
		t.Error("switching to an account whose key file is missing should fail")
	}
}

func TestHostMismatch(t *testing.T) {
	isolatedHome(t)
	repo := initRepo(t, "git@github.com:me/app.git")
	m := NewManager(config.NewAppConfig())
	m.Add(config.Account{Name: "gh", Token: &config.TokenConfig{Username: "u", Token: "t"}})
	m.Add(config.Account{Name: "gl", Token: &config.TokenConfig{Username: "u", Token: "t"}, Platform: &config.PlatformConfig{Type: "gitlab"}})
	m.Add(config.Account{Name: "alias", SSH: &config.SshConfig{KeyPath: "~/.ssh/x", HostAlias: "github-work"}})

	if _, _, mismatch := m.HostMismatch("gh", repo); mismatch {
		t.Error("github account on github repo flagged as mismatch")
	}
	remote, acct, mismatch := m.HostMismatch("gl", repo)
	if !mismatch || remote != "github.com" || acct != "gitlab.com" {
		t.Errorf("HostMismatch(gl) = %q, %q, %v", remote, acct, mismatch)
	}
	if _, _, mismatch := m.HostMismatch("alias", repo); mismatch {
		t.Error("an SSH host alias for the same host is not a mismatch")
	}
}

func TestAddNormalizesAndValidatesDomain(t *testing.T) {
	m := NewManager(config.NewAppConfig())
	if err := m.Add(config.Account{Name: "g", Platform: &config.PlatformConfig{Type: "gitea", Domain: " https://Git.Example.org/ "}}); err != nil {
		t.Fatal(err)
	}
	if got := m.Find("g").Platform.Domain; got != "git.example.org" {
		t.Errorf("stored domain = %q", got)
	}
	if err := m.Add(config.Account{Name: "bad", Platform: &config.PlatformConfig{Type: "gitea", Domain: "not a host"}}); err == nil {
		t.Error("invalid domain accepted")
	}
}
