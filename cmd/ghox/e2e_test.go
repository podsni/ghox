package main

// End-to-end tests: build the real ghox binary and drive it as a user would,
// in an isolated home directory, against local git repositories and a local
// HTTP server. Runs on Linux, macOS and Windows.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/podsni/ghox/internal/config"
)

var ghoxBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ghox-e2e-*")
	if err != nil {
		panic(err)
	}
	ghoxBin = filepath.Join(dir, "ghox")
	if runtime.GOOS == "windows" {
		ghoxBin += ".exe"
	}
	build := exec.Command("go", "build", "-o", ghoxBin, ".")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		panic("building ghox: " + err.Error())
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// sandbox is an isolated home for one test
type sandbox struct {
	t    *testing.T
	home string
	env  []string
}

func newSandbox(t *testing.T) *sandbox {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	home := t.TempDir()
	vars := map[string]string{
		"HOME":                home,
		"USERPROFILE":         home,
		"APPDATA":             filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":        filepath.Join(home, "AppData", "Local"),
		"XDG_CONFIG_HOME":     filepath.Join(home, ".config"),
		"GIT_CONFIG_GLOBAL":   filepath.Join(home, ".gitconfig"),
		"GIT_CONFIG_NOSYSTEM": "1",
		"GHOX_GITHUB_API":     "http://127.0.0.1:9", // never reach the real API
		"NO_COLOR":            "1",
	}
	var env []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); vars[strings.ToUpper(k)] == "" {
			env = append(env, kv)
		}
	}
	for k, v := range vars {
		env = append(env, k+"="+v)
		t.Setenv(k, v) // so config paths below resolve like the binary's
	}
	return &sandbox{t: t, home: home, env: env}
}

// run executes ghox (stdin is not a terminal) and returns output and exit code
func (s *sandbox) run(dir string, args ...string) (string, int) {
	s.t.Helper()
	cmd := exec.Command(ghoxBin, args...)
	cmd.Dir = dir
	cmd.Env = s.env
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		s.t.Fatalf("running ghox %v: %v", args, err)
	}
	return string(out), code
}

func (s *sandbox) git(dir string, args ...string) string {
	s.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = s.env
	out, err := cmd.CombinedOutput()
	if err != nil && !(len(args) > 1 && args[0] == "config") {
		s.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (s *sandbox) writeKey(name string) string {
	s.t.Helper()
	p := filepath.Join(s.home, ".ssh", name)
	os.MkdirAll(filepath.Dir(p), 0700)
	if err := os.WriteFile(p, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nx\n-----END OPENSSH PRIVATE KEY-----\n"), 0600); err != nil {
		s.t.Fatal(err)
	}
	return p
}

func (s *sandbox) writeConfig(cfg *config.AppConfig) {
	s.t.Helper()
	if err := config.Save(cfg); err != nil {
		s.t.Fatal(err)
	}
}

func (s *sandbox) loadConfig() *config.AppConfig {
	s.t.Helper()
	cfg, err := config.Load()
	if err != nil {
		s.t.Fatal(err)
	}
	return cfg
}

func (s *sandbox) repo(remote string) string {
	s.t.Helper()
	dir := filepath.Join(s.t.TempDir(), "repo")
	os.MkdirAll(dir, 0755)
	s.git(dir, "init", "-q")
	s.git(dir, "remote", "add", "origin", remote)
	return dir
}

func mustContain(t *testing.T, out, want string) {
	t.Helper()
	if !strings.Contains(out, want) {
		t.Fatalf("output does not contain %q:\n%s", want, out)
	}
}

func TestE2EVersionAndEmptyList(t *testing.T) {
	s := newSandbox(t)
	out, code := s.run(s.home, "--version")
	if code != 0 || !strings.Contains(out, "ghox") {
		t.Fatalf("--version: %d %q", code, out)
	}
	out, code = s.run(s.home, "list")
	if code != 0 {
		t.Fatalf("list exit %d", code)
	}
	mustContain(t, out, "No accounts configured")
}

func TestE2ESwitchStatusRemove(t *testing.T) {
	s := newSandbox(t)
	workKey := s.writeKey("id_work")
	cfg := config.NewAppConfig()
	cfg.Accounts = []config.Account{
		{Name: "work", GitUserName: "Work", GitEmail: "work@corp.com", SSH: &config.SshConfig{KeyPath: workKey}},
		{Name: "personal", GitUserName: "Me", GitEmail: "me@home.io", Token: &config.TokenConfig{Username: "meuser", Token: "tok123"}},
		{Name: "lab", GitEmail: "lab@corp.com", Token: &config.TokenConfig{Username: "labuser", Token: "x"}, Platform: &config.PlatformConfig{Type: "gitlab", Domain: "gitlab.lab.io"}},
	}
	s.writeConfig(cfg)
	repo := s.repo("git@github.com:me/app.git")

	// Switch by name (SSH): key pinned for this repo only, identity set
	out, code := s.run(repo, "switch", "work")
	if code != 0 {
		t.Fatalf("switch work: %d\n%s", code, out)
	}
	mustContain(t, out, "Switched to account: work")
	if got := s.git(repo, "config", "--local", "core.sshCommand"); !strings.Contains(got, filepath.ToSlash(workKey)) {
		t.Errorf("core.sshCommand = %q", got)
	}
	if got := s.git(repo, "config", "--local", "user.email"); got != "work@corp.com" {
		t.Errorf("user.email = %q", got)
	}
	out, _ = s.run(repo, "status")
	mustContain(t, out, "work")

	// Token switch rewrites the remote and stores the credential
	out, code = s.run(repo, "switch", "personal", "--method", "token")
	if code != 0 {
		t.Fatalf("switch personal: %d\n%s", code, out)
	}
	if got := s.git(repo, "config", "--local", "remote.origin.url"); got != "https://github.com/me/app.git" {
		t.Errorf("remote = %q", got)
	}
	if got := s.git(repo, "config", "--local", "core.sshCommand"); got != "" {
		t.Errorf("core.sshCommand left behind: %q", got)
	}
	creds, _ := os.ReadFile(filepath.Join(s.home, ".git-credentials"))
	if !strings.Contains(string(creds), "meuser:tok123@github.com") {
		t.Errorf(".git-credentials = %q", creds)
	}

	// Unknown method and account are errors
	if _, code := s.run(repo, "switch", "work", "--method", "carrier-pigeon"); code == 0 {
		t.Error("invalid --method accepted")
	}
	if _, code := s.run(repo, "switch", "nobody"); code == 0 {
		t.Error("unknown account accepted")
	}

	// An account on another host needs --force (no terminal to confirm)
	out, code = s.run(repo, "switch", "lab")
	if code == 0 {
		t.Fatalf("host-changing switch went through without --force:\n%s", out)
	}
	mustContain(t, out, "--force")
	if _, code = s.run(repo, "switch", "lab", "--force"); code != 0 {
		t.Fatal("switch lab --force failed")
	}
	if got := s.git(repo, "config", "--local", "remote.origin.url"); got != "https://gitlab.lab.io/me/app.git" {
		t.Errorf("remote after forced switch = %q", got)
	}

	// No account name and no terminal: a clear error, not a crash
	out, code = s.run(repo, "switch")
	if code == 0 {
		t.Error("interactive switch without terminal succeeded")
	}
	mustContain(t, out, "terminal")

	// Remove: confirmation flag required without a terminal; token cleaned up
	if _, code = s.run(repo, "remove", "personal"); code == 0 {
		t.Error("remove without -y and without terminal succeeded")
	}
	if out, code = s.run(repo, "remove", "personal", "-y"); code != 0 {
		t.Fatalf("remove -y: %d\n%s", code, out)
	}
	if s.loadConfig().Accounts[1].Name != "lab" || len(s.loadConfig().Accounts) != 2 {
		t.Errorf("accounts after remove = %+v", s.loadConfig().Accounts)
	}
	creds, _ = os.ReadFile(filepath.Join(s.home, ".git-credentials"))
	if strings.Contains(string(creds), "meuser") {
		t.Errorf("removed account's token still stored: %q", creds)
	}
}

func TestE2ENotARepository(t *testing.T) {
	s := newSandbox(t)
	cfg := config.NewAppConfig()
	cfg.Accounts = []config.Account{{Name: "a", Token: &config.TokenConfig{Username: "u", Token: "t"}}}
	s.writeConfig(cfg)
	out, code := s.run(s.home, "switch", "a")
	if code == 0 {
		t.Fatal("switch outside a repository succeeded")
	}
	mustContain(t, out, "Not in a git repository")
}

func TestE2ECorruptConfig(t *testing.T) {
	s := newSandbox(t)
	path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ghox", "config.json")
	if runtime.GOOS == "windows" {
		path = filepath.Join(os.Getenv("APPDATA"), "ghox", "config.json")
	}
	os.MkdirAll(filepath.Dir(path), 0700)
	os.WriteFile(path, []byte("{broken"), 0600)
	out, code := s.run(s.home, "list")
	if code == 0 {
		t.Fatal("list with corrupt config succeeded")
	}
	mustContain(t, out, "config.json.bak")
	if data, _ := os.ReadFile(path); string(data) != "{broken" {
		t.Error("corrupt config was overwritten")
	}
}

func TestE2EDownload(t *testing.T) {
	s := newSandbox(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/export":
			w.Header().Set("Content-Disposition", `attachment; filename="data.json"`)
			json.NewEncoder(w).Encode(map[string]int{"n": 1})
		case "/a.txt":
			w.Write([]byte("A"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	out := filepath.Join(s.home, "dl")

	if o, code := s.run(s.home, "dlx", "-d", out, srv.URL+"/export"); code != 0 {
		t.Fatalf("dlx: %d\n%s", code, o)
	}
	if _, err := os.Stat(filepath.Join(out, "data.json")); err != nil {
		t.Error("Content-Disposition name not used")
	}
	if o, code := s.run(s.home, "dlx", "-d", out, srv.URL+"/a.txt"); code != 0 {
		t.Fatalf("dlx a.txt: %d\n%s", code, o)
	}
	// Existing file is kept unless --overwrite
	if _, code := s.run(s.home, "dlx", "-d", out, srv.URL+"/a.txt"); code == 0 {
		t.Error("existing file overwritten without -w")
	}
	if _, code := s.run(s.home, "dlx", "-w", "-d", out, srv.URL+"/a.txt"); code != 0 {
		t.Error("-w failed")
	}
	if o, code := s.run(s.home, "dlx", srv.URL+"/missing"); code == 0 || !strings.Contains(o, "404") {
		t.Errorf("404 download: %d %q", code, o)
	}

	list := filepath.Join(s.home, "urls.txt")
	os.WriteFile(list, []byte("# list\n"+srv.URL+"/a.txt\n\n"+srv.URL+"/export\n"), 0644)
	listDir := filepath.Join(s.home, "fromlist")
	if o, code := s.run(s.home, "dlx", "list", list, "-d", listDir); code != 0 {
		t.Fatalf("dlx list: %d\n%s", code, o)
	}
	for _, f := range []string{"a.txt", "data.json"} {
		if _, err := os.Stat(filepath.Join(listDir, f)); err != nil {
			t.Errorf("dlx list did not save %s", f)
		}
	}
}

func TestE2EGitShortcuts(t *testing.T) {
	s := newSandbox(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	s.git(filepath.Dir(remote), "init", "-q", "--bare", remote)
	work := filepath.Join(t.TempDir(), "work")
	s.git(filepath.Dir(work), "clone", "-q", remote, work)
	s.git(work, "config", "user.name", "T")
	s.git(work, "config", "user.email", "t@example.com")

	os.MkdirAll(filepath.Join(work, "sub"), 0755)
	os.WriteFile(filepath.Join(work, "top.txt"), []byte("top"), 0644)
	os.WriteFile(filepath.Join(work, "sub", "s.txt"), []byte("s"), 0644)

	// shovenc from a subdirectory adds the whole tree and sets upstream
	if o, code := s.run(filepath.Join(work, "sub"), "shovenc", "first"); code != 0 {
		t.Fatalf("shovenc: %d\n%s", code, o)
	}
	if got := s.git(remote, "log", "--oneline", "-1", "--name-only", "--format="); !strings.Contains(got, "top.txt") {
		t.Errorf("pushed commit files = %q", got)
	}
	// Nothing to commit is not an error
	if o, code := s.run(work, "shovenc", "again"); code != 0 {
		t.Errorf("shovenc with clean tree: %d\n%s", code, o)
	}
	if _, code := s.run(work, "gcb", "feature/x"); code != 0 {
		t.Error("gcb failed")
	}
	if got := s.git(work, "rev-parse", "--abbrev-ref", "HEAD"); got != "feature/x" {
		t.Errorf("branch = %q", got)
	}
	if _, code := s.run(work, "gco", "does-not-exist"); code == 0 {
		t.Error("gco of a missing branch succeeded")
	}
	if _, code := s.run(s.home, "shovenc", "x"); code == 0 {
		t.Error("shovenc outside a repository succeeded")
	}
}

func TestE2EUninstallDryRun(t *testing.T) {
	s := newSandbox(t)
	out, code := s.run(s.home, "uninstall", "--dry-run")
	if code != 0 {
		t.Fatalf("uninstall --dry-run: %d\n%s", code, out)
	}
	mustContain(t, out, "Dry run")
	if _, err := os.Stat(ghoxBin); err != nil {
		t.Fatal("dry run removed the binary")
	}
}

func TestE2EUpdateCheckOffline(t *testing.T) {
	s := newSandbox(t)
	out, code := s.run(s.home, "update", "--check")
	if code == 0 {
		t.Fatalf("update --check against an unreachable API succeeded:\n%s", out)
	}
	mustContain(t, out, "Failed to check for updates")
}
