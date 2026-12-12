package download

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func newTestServer() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/file.txt", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("hello")) })
	mux.HandleFunc("/dl", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="report final.csv"`)
		w.Write([]byte("csv"))
	})
	mux.HandleFunc("/evil", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="../../escape.txt"`)
		w.Write([]byte("x"))
	})
	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/file.txt", http.StatusFound) })
	return httptest.NewServer(mux)
}

func TestFromURLPicksFileNames(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	dir := t.TempDir()

	cases := map[string]string{
		"/dl":    "report final.csv", // Content-Disposition wins
		"/evil":  "escape.txt",       // directories stripped from server names
		"/redir": "file.txt",         // name of the final URL after redirects
	}
	for path, want := range cases {
		if err := FromURL(srv.URL+path, Options{OutputDir: dir, FollowRedirects: true}); err != nil {
			t.Fatalf("FromURL(%s): %v", path, err)
		}
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Errorf("FromURL(%s) did not create %s", path, want)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
		t.Error("server-provided name escaped the output directory")
	}
}

func TestFromURLOutputPathCreatesDirectories(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	dir := t.TempDir()
	if err := FromURL(srv.URL+"/file.txt", Options{OutputDir: dir, Output: filepath.Join("a", "b", "x.txt")}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "a", "b", "x.txt")); err != nil || string(data) != "hello" {
		t.Errorf("file = %q, %v", data, err)
	}
}

func TestFromURLRejectsNonHTTP(t *testing.T) {
	for _, u := range []string{"not-a-url", "ftp://example.com/x", "file:///etc/passwd", "http://"} {
		if err := FromURL(u, Options{OutputDir: t.TempDir()}); err == nil {
			t.Errorf("FromURL(%q) should fail", u)
		}
	}
}

func TestParseRawGitHubURL(t *testing.T) {
	p, err := parseGitURL("https://raw.githubusercontent.com/podsni/ghox/main/scripts/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	if p.Platform != "github" || p.Owner != "podsni" || p.Repo != "ghox" || p.Branch != "main" || p.FilePath != "scripts/install.sh" || p.IsDirectory {
		t.Errorf("parsed = %+v", p)
	}
}

func TestFormatBytes(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KB", 3 * 1024 * 1024: "3.0 MB", 5 * 1024 * 1024 * 1024: "5.0 GB"} {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", n, got, want)
		}
	}
}
