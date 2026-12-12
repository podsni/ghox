package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeHost(t *testing.T) {
	cases := map[string]string{
		"github.com":                     "github.com",
		"  https://Git.Example.ORG/  ":   "git.example.org",
		"http://user:pw@git.lab.io:8443": "git.lab.io:8443",
		"git.example.org/group/repo":     "git.example.org",
		"ssh://git@code.corp:2222/x.git": "code.corp:2222",
		"gitea.local.":                   "gitea.local",
		"":                               "",
	}
	for in, want := range cases {
		if got := NormalizeHost(in); got != want {
			t.Errorf("NormalizeHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHostWithoutPort(t *testing.T) {
	for in, want := range map[string]string{
		"git.lab.io:2222": "git.lab.io",
		"git.lab.io":      "git.lab.io",
		"[::1]":           "[::1]",
	} {
		if got := HostWithoutPort(in); got != want {
			t.Errorf("HostWithoutPort(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateHost(t *testing.T) {
	for _, ok := range []string{"github.com", "git.example.org:2222", "localhost", "a-b.c"} {
		if err := ValidateHost(ok); err != nil {
			t.Errorf("ValidateHost(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"", "git example.org", "host:", "host:abc", ".lead", "-dash", "under_score.io"} {
		if err := ValidateHost(bad); err == nil {
			t.Errorf("ValidateHost(%q) should fail", bad)
		}
	}
}

func TestBuildRemoteURLCustomDomains(t *testing.T) {
	cases := []struct {
		platform, domain, path string
		ssh                    bool
		want                   string
	}{
		{"github", "", "me/repo", true, "git@github.com:me/repo.git"},
		{"github", "", "me/repo", false, "https://github.com/me/repo.git"},
		{"gitea", "https://git.example.org/", "me/repo", true, "git@git.example.org:me/repo.git"},
		{"gitea", "https://git.example.org/", "me/repo", false, "https://git.example.org/me/repo.git"},
		{"gitlab", "gitlab.lab.io:2222", "grp/sub/proj", true, "ssh://git@gitlab.lab.io:2222/grp/sub/proj.git"},
		{"gitlab", "gitlab.lab.io:2222", "grp/sub/proj", false, "https://gitlab.lab.io/grp/sub/proj.git"},
	}
	for _, c := range cases {
		if got := BuildRemoteURL(c.platform, c.domain, c.path, c.ssh); got != c.want {
			t.Errorf("BuildRemoteURL(%q, %q, %q, %v) = %q, want %q", c.platform, c.domain, c.path, c.ssh, got, c.want)
		}
	}
}

func TestSSHCommandRoundTrip(t *testing.T) {
	for _, key := range []string{
		"/home/me/.ssh/id_work",
		"/home/me/my keys/id \"quoted\"",
		"C:/Users/Me/.ssh/id_ed25519",
	} {
		cmd := SSHCommandForKey(key)
		if !strings.Contains(cmd, "IdentitiesOnly=yes") {
			t.Errorf("SSHCommandForKey(%q) = %q, missing IdentitiesOnly", key, cmd)
		}
		if got := KeyFromSSHCommand(cmd); got != filepath.ToSlash(key) {
			t.Errorf("KeyFromSSHCommand(SSHCommandForKey(%q)) = %q", key, got)
		}
	}
	if got := KeyFromSSHCommand("ssh -o BatchMode=yes"); got != "" {
		t.Errorf("command without -i gave key %q", got)
	}
}

func withHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func TestCredentialUsernameAndRemoveCredential(t *testing.T) {
	home := withHome(t)
	credPath := filepath.Join(home, ".git-credentials")
	content := "https://alice:t1@codeberg.org\nhttps://bob:t2@git.example.org\nhttps://carol:t3@codeberg.org\n"
	if err := os.WriteFile(credPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	if got := CredentialUsername("git.example.org"); got != "bob" {
		t.Errorf("CredentialUsername = %q, want bob", got)
	}

	removed, err := RemoveCredential("alice", "codeberg.org")
	if err != nil || !removed {
		t.Fatalf("RemoveCredential = %v, %v", removed, err)
	}
	data, _ := os.ReadFile(credPath)
	if strings.Contains(string(data), "alice") || !strings.Contains(string(data), "carol") || !strings.Contains(string(data), "bob") {
		t.Errorf("credentials after removal:\n%s", data)
	}

	removed, err = RemoveCredential("nobody", "codeberg.org")
	if err != nil || removed {
		t.Errorf("removing a missing entry = %v, %v", removed, err)
	}
}

func TestRemoveCredentialWithoutFile(t *testing.T) {
	withHome(t)
	if removed, err := RemoveCredential("alice", "github.com"); err != nil || removed {
		t.Errorf("RemoveCredential without file = %v, %v", removed, err)
	}
}
