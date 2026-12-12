package git

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUpdateCredentialLinesReplacesOnlyExactHost(t *testing.T) {
	existing := strings.Join([]string{
		"https://old:oldtoken@github.com",
		"https://me:tok@github.company.com",
		"https://me:tok@gist.github.com",
		"https://other:pw@gitlab.com",
		"",
	}, "\n")

	got := UpdateCredentialLines(existing, "newuser", "newtoken", "github.com")
	lines := strings.Split(strings.TrimSpace(got), "\n")

	want := []string{
		"https://me:tok@github.company.com",
		"https://me:tok@gist.github.com",
		"https://other:pw@gitlab.com",
		"https://newuser:newtoken@github.com",
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), len(want), got)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}
	if !strings.HasSuffix(got, "\n") {
		t.Error("credentials file must end with a newline")
	}
}

func TestUpdateCredentialLinesEscapesSpecialCharacters(t *testing.T) {
	got := UpdateCredentialLines("", "user name", "p@ss:w/rd #1", "git.example.com:8443")
	line := strings.TrimSpace(got)
	if strings.Count(line, "@") != 1 {
		t.Errorf("only the user-info separator may be a raw '@': %q", line)
	}
	if !strings.HasSuffix(line, "@git.example.com:8443") {
		t.Errorf("host not preserved: %q", line)
	}
	// Replacing again must find and replace the same host (port included)
	again := UpdateCredentialLines(got, "u2", "t2", "git.example.com:8443")
	if strings.Count(again, "git.example.com:8443") != 1 {
		t.Errorf("host duplicated:\n%s", again)
	}
}

func TestWriteCredentials(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	if err := WriteCredentials("alice", "tok1", "github.com"); err != nil {
		t.Fatalf("WriteCredentials() error = %v", err)
	}
	if err := WriteCredentials("alice", "tok2", "github.com"); err != nil {
		t.Fatalf("WriteCredentials() error = %v", err)
	}
	if err := WriteCredentials("bob", "tokb", "gitlab.com"); err != nil {
		t.Fatalf("WriteCredentials() error = %v", err)
	}

	path := filepath.Join(home, ".git-credentials")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if strings.Contains(content, "tok1") {
		t.Error("old token should have been replaced")
	}
	if !strings.Contains(content, "alice:tok2@github.com") || !strings.Contains(content, "bob:tokb@gitlab.com") {
		t.Errorf("unexpected credentials:\n%s", content)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0600 {
			t.Errorf("credentials mode = %o, want 600", info.Mode().Perm())
		}
	}
}

func TestTokenAPIBase(t *testing.T) {
	tests := []struct{ platform, domain, api, want string }{
		{"github", "", "", "https://api.github.com"},
		{"github", "ghe.example.com", "", "https://ghe.example.com/api/v3"},
		{"gitlab", "", "", "https://gitlab.com/api/v4"},
		{"gitlab", "gl.example.com", "", "https://gl.example.com/api/v4"},
		{"codeberg", "", "", "https://codeberg.org/api/v1"},
		{"gitea", "git.example.com", "", "https://git.example.com/api/v1"},
		{"bitbucket", "", "", "https://api.bitbucket.org/2.0"},
		{"github", "x.example.com", "https://custom.example.com/api/", "https://custom.example.com/api"},
	}
	for _, tt := range tests {
		if got := TokenAPIBase(tt.platform, tt.domain, tt.api); got != tt.want {
			t.Errorf("TokenAPIBase(%q,%q,%q) = %q, want %q", tt.platform, tt.domain, tt.api, got, tt.want)
		}
	}
}

func TestTestTokenAuth(t *testing.T) {
	var gotUser, gotPass, gotPrivate string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPass, _ = r.BasicAuth()
		gotPrivate = r.Header.Get("PRIVATE-TOKEN")
		if r.URL.Path != "/user" {
			http.NotFound(w, r)
			return
		}
		if gotPass == "good" || gotPrivate == "good" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	ok, msg, err := testTokenAuth(server.Client(), server.URL+"/user", "github", "alice", "good")
	if err != nil || !ok || msg != "HTTP 200 OK" {
		t.Errorf("valid token: ok=%v msg=%q err=%v", ok, msg, err)
	}
	if gotUser != "alice" || gotPass != "good" {
		t.Errorf("basic auth not sent: %q/%q", gotUser, gotPass)
	}

	ok, msg, err = testTokenAuth(server.Client(), server.URL+"/user", "github", "alice", "bad")
	if err != nil || ok || msg != "HTTP 401" {
		t.Errorf("invalid token: ok=%v msg=%q err=%v", ok, msg, err)
	}

	ok, _, err = testTokenAuth(server.Client(), server.URL+"/user", "gitlab", "alice", "good")
	if err != nil || !ok {
		t.Errorf("gitlab token: ok=%v err=%v", ok, err)
	}
	if gotPrivate != "good" {
		t.Errorf("gitlab must use the PRIVATE-TOKEN header, got %q", gotPrivate)
	}
}

func TestTestTokenAuthNetworkError(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	url := server.URL
	server.Close()
	ok, msg, err := testTokenAuth(http.DefaultClient, url+"/user", "github", "u", "t")
	if ok || err == nil || msg != "network error" {
		t.Errorf("expected network error, got ok=%v msg=%q err=%v", ok, msg, err)
	}
}

func TestCredentialHelperValueQuotesPath(t *testing.T) {
	got := CredentialHelperValue(filepath.Join("/home/a b", ".git-credentials"))
	if got != `store --file "/home/a b/.git-credentials"` {
		t.Errorf("CredentialHelperValue = %q", got)
	}
	if got := CredentialHelperValue(`/tmp/$x"y`); got != `store --file "/tmp/\$x\"y"` {
		t.Errorf("special characters not escaped: %q", got)
	}
}

func TestCredentialHelperIsUsedByGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	credPath := filepath.Join(dir, "my creds", ".git-credentials")
	if err := os.MkdirAll(filepath.Dir(credPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credPath, []byte("https://alice:s3cret@example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "-c", "credential.helper=", "-c", "credential.helper="+CredentialHelperValue(credPath), "credential", "fill")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "HOME="+t.TempDir())
	cmd.Stdin = strings.NewReader("protocol=https\nhost=example.com\n\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git credential fill: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "password=s3cret") {
		t.Errorf("git did not read the credentials file:\n%s", out)
	}
}
