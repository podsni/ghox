package download

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	tests := map[string]string{
		"file.txt":            "file.txt",
		"../../.bashrc":       ".bashrc",
		"/etc/passwd":         "passwd",
		`..\..\evil.exe`:      "evil.exe",
		"dir/sub/archive.zip": "archive.zip",
		"..":                  "",
		".":                   "",
		"":                    ".",
	}
	for in, want := range tests {
		got := sanitizeFilename(in)
		if in == "" {
			want = "" // path.Base("") is "."
		}
		if got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFilenameFromURL(t *testing.T) {
	tests := map[string]string{
		"https://example.com/a/b/file.tar.gz":       "file.tar.gz",
		"https://example.com/file.zip?token=1#frag": "file.zip",
		"https://example.com/":                      "",
		"https://example.com":                       "",
		"https://example.com/dir/":                  "",
	}
	for in, want := range tests {
		if got := getFilenameFromURL(in); got != want {
			t.Errorf("getFilenameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFilenameFromHeader(t *testing.T) {
	tests := map[string]string{
		`attachment; filename="report.pdf"`:            "report.pdf",
		`attachment; filename=report.pdf`:              "report.pdf",
		`attachment; filename="../../../etc/cron.d/x"`: "x",
		`inline`: "",
		"":       "",
	}
	for in, want := range tests {
		if got := getFilenameFromHeader(in); got != want {
			t.Errorf("getFilenameFromHeader(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFromURLDownloadsAndRefusesOverwrite(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("a User-Agent should be sent")
		}
		w.Write([]byte("hello world"))
	}))
	defer server.Close()

	dir := t.TempDir()
	opts := Options{OutputDir: dir, FollowRedirects: true}
	if err := FromURL(server.URL+"/greeting.txt", opts); err != nil {
		t.Fatalf("FromURL() error = %v", err)
	}
	target := filepath.Join(dir, "greeting.txt")
	if data, _ := os.ReadFile(target); string(data) != "hello world" {
		t.Errorf("content = %q", data)
	}

	if err := FromURL(server.URL+"/greeting.txt", opts); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("second download must refuse to overwrite, got %v", err)
	}
	opts.Overwrite = true
	if err := FromURL(server.URL+"/greeting.txt", opts); err != nil {
		t.Errorf("overwrite download failed: %v", err)
	}

	// No temporary files left behind
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("unexpected files in output dir: %v", entries)
	}
}

func TestFromURLHTTPErrorLeavesNoFile(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	dir := t.TempDir()
	err := FromURL(server.URL+"/missing.bin", Options{OutputDir: dir, FollowRedirects: true})
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected a 404 error, got %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("failed download left files behind: %v", entries)
	}
}

func TestFromURLIgnoresPathTraversalInContentDisposition(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="../../escaped.txt"`)
		w.Write([]byte("data"))
	}))
	defer server.Close()

	root := t.TempDir()
	out := filepath.Join(root, "a", "b")
	// The URL path ends with "/" so the name comes from the header
	if err := FromURL(server.URL+"/dl/", Options{OutputDir: out, FollowRedirects: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "escaped.txt")); err != nil {
		t.Errorf("file should be inside the output dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "escaped.txt")); err == nil {
		t.Error("file escaped the output directory")
	}
}

func TestMultipleReportsFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "bad") {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer server.Close()

	dir := t.TempDir()
	opts := Options{OutputDir: dir, FollowRedirects: true}
	err := Multiple([]string{server.URL + "/good", server.URL + "/bad"}, opts)
	if err == nil || !strings.Contains(err.Error(), "1 of 2") {
		t.Errorf("Multiple() = %v, want a '1 of 2 downloads failed' error", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "good")); statErr != nil {
		t.Error("the successful download should still be saved")
	}
	if err := Multiple([]string{server.URL + "/good2"}, opts); err != nil {
		t.Errorf("all-success Multiple() = %v", err)
	}
}

func TestParseGitURL(t *testing.T) {
	tests := []struct {
		url            string
		platform       string
		owner, repo    string
		branch, path   string
		isDir, wantErr bool
	}{
		{"https://github.com/o/r/blob/main/src/a.go", "github", "o", "r", "main", "src/a.go", false, false},
		{"https://github.com/o/r/blob/main/src/a.go#L10", "github", "o", "r", "main", "src/a.go", false, false},
		{"https://github.com/o/r/tree/dev/pkg/x", "github", "o", "r", "dev", "pkg/x", true, false},
		{"https://github.com/o/r/tree/dev", "github", "o", "r", "dev", "", true, false}, // used to fall back to branch "main"
		{"https://github.com/o/r/tree/dev/", "github", "o", "r", "dev", "", true, false},
		{"https://github.com/o/r", "github", "o", "r", "", "", true, false}, // default branch
		{"https://github.com/o/r.git", "github", "o", "r", "", "", true, false},
		{"https://gitlab.com/o/r/-/blob/main/README.md", "gitlab", "o", "r", "main", "README.md", false, false},
		{"https://gitlab.com/o/r/-/tree/main", "gitlab", "o", "r", "main", "", true, false},
		{"https://example.com/o/r", "", "", "", "", "", false, true},
	}
	for _, tt := range tests {
		p, err := parseGitURL(tt.url)
		if (err != nil) != tt.wantErr {
			t.Errorf("parseGitURL(%q) error = %v, wantErr %v", tt.url, err, tt.wantErr)
			continue
		}
		if tt.wantErr {
			continue
		}
		if p.Platform != tt.platform || p.Owner != tt.owner || p.Repo != tt.repo || p.Branch != tt.branch || p.FilePath != tt.path || p.IsDirectory != tt.isDir {
			t.Errorf("parseGitURL(%q) = %+v", tt.url, p)
		}
	}
}

func TestGitFileRejectsDirectoryURL(t *testing.T) {
	err := GitFile("https://github.com/o/r/tree/main/src", GitOptions{})
	if err == nil || !strings.Contains(err.Error(), "directory") {
		t.Errorf("GitFile() on a directory URL = %v, want a directory error", err)
	}
}

func TestContentsAPIURL(t *testing.T) {
	p := &ParsedGitURL{Owner: "o", Repo: "r", Branch: "feature/x y"}
	got := contentsAPIURL(p, "dir with space/file#1.txt")
	want := "https://api.github.com/repos/o/r/contents/dir%20with%20space/file%231.txt?ref=feature%2Fx+y"
	if got != want {
		t.Errorf("contentsAPIURL = %q, want %q", got, want)
	}
	p.Branch = ""
	if got := contentsAPIURL(p, ""); strings.Contains(got, "ref=") {
		t.Errorf("no ref expected for the default branch: %q", got)
	}
}

func TestToRawURL(t *testing.T) {
	p := &ParsedGitURL{Platform: "github", Owner: "o", Repo: "r", Branch: "main", FilePath: "a/b.txt"}
	if got := toRawURL(p); got != "https://raw.githubusercontent.com/o/r/main/a/b.txt" {
		t.Errorf("toRawURL = %q", got)
	}
}
