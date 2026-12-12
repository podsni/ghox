package ssh

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleConfig = `Host work
  HostName github.com
  IdentityFile ~/.ssh/work

Host github.com
  HostName github.com
  User git
  IdentityFile ~/.ssh/old
  IdentitiesOnly yes

Match host example.com
  User someone

Host *
  ServerAliveInterval 60
`

func TestSetHostBlockReplacesOnlyTarget(t *testing.T) {
	block := buildHostBlock("github.com", "~/.ssh/new", "github.com")
	got := SetHostBlock(sampleConfig, "github.com", block)

	if strings.Contains(got, "~/.ssh/old") {
		t.Error("old block should have been replaced")
	}
	if !strings.Contains(got, "IdentityFile ~/.ssh/new") {
		t.Error("new block missing")
	}
	for _, keep := range []string{"Host work", "IdentityFile ~/.ssh/work", "Match host example.com", "User someone", "Host *", "ServerAliveInterval 60"} {
		if !strings.Contains(got, keep) {
			t.Errorf("%q was lost:\n%s", keep, got)
		}
	}
	// The blank line between blocks must survive
	if !strings.Contains(got, "IdentitiesOnly yes\n\nMatch host example.com") {
		t.Errorf("blocks are no longer separated:\n%s", got)
	}
}

func TestSetHostBlockDoesNotSwallowMatchBlock(t *testing.T) {
	cfg := "Host github.com\n  User git\n\nMatch host example.com\n  User other\n"
	got := SetHostBlock(cfg, "github.com", "Host github.com\n  User x")
	if !strings.Contains(got, "Match host example.com\n  User other") {
		t.Errorf("Match block was swallowed:\n%s", got)
	}
}

func TestSetHostBlockAppendsWhenMissing(t *testing.T) {
	got := SetHostBlock("Host a\n  User x\n", "b", "Host b\n  User y")
	if got != "Host a\n  User x\n\nHost b\n  User y\n" {
		t.Errorf("unexpected result:\n%q", got)
	}
	if got := SetHostBlock("", "b", "Host b\n  User y"); got != "Host b\n  User y\n" {
		t.Errorf("unexpected result for empty config: %q", got)
	}
	// no trailing newline in the existing content
	if got := SetHostBlock("Host a", "b", "Host b"); got != "Host a\n\nHost b\n" {
		t.Errorf("unexpected result: %q", got)
	}
}

func TestSetHostBlockIsIdempotent(t *testing.T) {
	block := buildHostBlock("github.com", "~/.ssh/k", "github.com")
	once := SetHostBlock(sampleConfig, "github.com", block)
	twice := SetHostBlock(once, "github.com", block)
	if once != twice {
		t.Errorf("applying the same block twice changed the file:\n--- once\n%s\n--- twice\n%s", once, twice)
	}
}

func TestHostMatchingIsExactAndCaseInsensitiveKeyword(t *testing.T) {
	if !containsHostBlock("host github.com\n  User git\n", "github.com") {
		t.Error("lowercase 'host' keyword should match")
	}
	if containsHostBlock("Host github.com.evil\n", "github.com") {
		t.Error("a different host must not match")
	}
	if containsHostBlock("Host github.com other\n", "github.com") {
		t.Error("multi-pattern Host lines are not ours and must not match")
	}
	if !containsHostBlock("  Host github.com  \r\n", "github.com") {
		t.Error("indented / CRLF Host line should match")
	}
}

func TestRemoveHostBlocks(t *testing.T) {
	got := removeHostBlocks(sampleConfig, "github.com")
	if strings.Contains(got, "~/.ssh/old") || strings.Contains(got, "Host github.com") {
		t.Errorf("block not removed:\n%s", got)
	}
	for _, keep := range []string{"Host work", "Match host example.com", "Host *"} {
		if !strings.Contains(got, keep) {
			t.Errorf("%q was lost:\n%s", keep, got)
		}
	}
	if strings.Contains(got, "\n\n\n") {
		t.Errorf("left a run of blank lines:\n%q", got)
	}

	if got := removeHostBlocks("Host only\n  User x\n", "only"); got != "" {
		t.Errorf("removing the only block should leave an empty file, got %q", got)
	}
	dup := "Host a\n  User 1\n\nHost a\n  User 2\n"
	if got := removeHostBlocks(dup, "a"); got != "" {
		t.Errorf("all duplicate blocks should be removed, got %q", got)
	}
}

func TestBuildHostBlockQuotesPathsWithSpaces(t *testing.T) {
	keyPath := filepath.Join("C:", "Users", "Jane Doe", ".ssh", "id")
	block := buildHostBlock("h", keyPath, "github.com")
	// Windows paths are written with forward slashes (OpenSSH accepts them)
	if !strings.Contains(block, `IdentityFile "`+filepath.ToSlash(keyPath)+`"`) {
		t.Errorf("path with spaces must be quoted:\n%s", block)
	}
	if !strings.Contains(buildHostBlock("h", "~/.ssh/id", "x"), "IdentityFile ~/.ssh/id\n") {
		t.Error("plain paths must stay unquoted")
	}
}

func TestEnsureConfigBlockRoundTrip(t *testing.T) {
	home := setHome(t)

	if err := EnsureConfigBlock("github.com", "~/.ssh/a", ""); err != nil {
		t.Fatal(err)
	}
	if err := EnsureConfigBlock("github.com", "~/.ssh/b", ""); err != nil {
		t.Fatal(err)
	}
	block, err := GetHostBlock("github.com")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(block, "IdentityFile ~/.ssh/b") || strings.Contains(block, "~/.ssh/a") {
		t.Errorf("block not updated:\n%s", block)
	}
	data, _ := os.ReadFile(home + "/.ssh/config")
	if strings.Count(string(data), "Host github.com") != 1 {
		t.Errorf("duplicate Host block:\n%s", data)
	}

	if err := RemoveHostBlock("github.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := GetHostBlock("github.com"); err == nil {
		t.Error("block should be gone")
	}
	if err := RemoveHostBlock("github.com"); err != nil {
		t.Errorf("removing a missing block should not fail: %v", err)
	}
}
