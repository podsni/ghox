package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/podsni/ghox/internal/config"
)

func TestRootCommandIsNamedGhox(t *testing.T) {
	root := NewRootCmd()
	if root.Use != "ghox" {
		t.Errorf("root command Use = %q, want ghox", root.Use)
	}
	for _, text := range []string{root.Short, root.Long} {
		if strings.Contains(strings.ToLower(text), "ghex") {
			t.Errorf("leftover old name in %q", text)
		}
	}
}

func TestRootCommandRegistersAllSubcommands(t *testing.T) {
	root := NewRootCmd()
	have := map[string]bool{}
	for _, c := range root.Commands() {
		have[c.Name()] = true
	}
	for _, name := range []string{"version", "status", "list", "switch", "health", "log", "add", "remove", "edit",
		"ssh", "global-ssh", "test", "dlx", "update", "uninstall", "gs", "gp", "shove", "setname", "showconfig"} {
		if !have[name] {
			t.Errorf("subcommand %q is not registered", name)
		}
	}
}

func TestVersionFlag(t *testing.T) {
	old := Version
	Version = "1.2.3"
	t.Cleanup(func() { Version = old })

	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"--version"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "ghox v1.2.3" {
		t.Errorf("--version printed %q", out.String())
	}
}

func TestRemoveAndEditAcceptAnAccountArgument(t *testing.T) {
	root := NewRootCmd()
	for _, name := range []string{"remove", "edit"} {
		cmd, _, err := root.Find([]string{name})
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Args(cmd, []string{"work"}); err != nil {
			t.Errorf("%s should accept one account name: %v", name, err)
		}
		if err := cmd.Args(cmd, []string{"a", "b"}); err == nil {
			t.Errorf("%s should reject two arguments", name)
		}
	}
}

func TestFindAccountIndex(t *testing.T) {
	cfg := &config.AppConfig{Accounts: []config.Account{{Name: "Work"}, {Name: "personal"}}}
	if got := findAccountIndex(cfg, "work"); got != 0 {
		t.Errorf("findAccountIndex(work) = %d", got)
	}
	if got := findAccountIndex(cfg, "PERSONAL"); got != 1 {
		t.Errorf("findAccountIndex(PERSONAL) = %d", got)
	}
	if got := findAccountIndex(cfg, "nope"); got != -1 {
		t.Errorf("findAccountIndex(nope) = %d", got)
	}
}

func TestShortTimestampNeverPanics(t *testing.T) {
	oldLocal := time.Local
	time.Local = time.FixedZone("WIB", 7*3600)
	t.Cleanup(func() { time.Local = oldLocal })
	if got := shortTimestamp("2026-12-12T10:20:30Z"); got != "2026-12-12 17:20:30" {
		t.Errorf("UTC timestamp should be shown in local time, got %q", got)
	}
	for _, ts := range []string{"", "x", "2026-12-12"} {
		if got := shortTimestamp(ts); got != ts {
			t.Errorf("shortTimestamp(%q) = %q", ts, got)
		}
	}
}

func TestExpandKeyPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if got := ExpandKeyPath("~/.ssh/id_ed25519"); got != filepath.Join(home, ".ssh", "id_ed25519") {
		t.Errorf("ExpandKeyPath = %q", got)
	}
	if got := ExpandKeyPath("/abs/key"); got != "/abs/key" {
		t.Errorf("absolute path changed: %q", got)
	}
}

func TestRunGitRecordsFailureStatus(t *testing.T) {
	exitStatus = 0
	t.Cleanup(func() { exitStatus = 0 })

	dir := t.TempDir()
	cwd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(cwd) })
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))

	if runGit("rev-parse", "--is-inside-work-tree") {
		t.Skip("git unavailable or temp dir is inside a repository")
	}
	if exitStatus == 0 {
		t.Error("a failing git command must set a non-zero exit status")
	}
}

func TestGitURLDetection(t *testing.T) {
	for url, want := range map[string]bool{
		"https://github.com/o/r": true,
		"git@github.com:o/r.git": true,
		"ssh://git@host/o/r":     true,
		"list":                   false,
		"--help":                 false,
	} {
		if got := isGitURL(url); got != want {
			t.Errorf("isGitURL(%q) = %v, want %v", url, got, want)
		}
	}
}
