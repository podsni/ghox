package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCompareVersionsPrerelease(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0.0-beta.2", "1.0.0-beta.10", -1}, // numeric identifiers compare numerically
		{"1.0.0-beta.10", "1.0.0-beta.2", 1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0-alpha.1", "1.0.0-beta", -1},
		{"1.0.0-1", "1.0.0-alpha", -1}, // numeric < alphanumeric
		{"1.0.0-rc.1", "1.0.0", -1},
		{"1.0.0+build5", "1.0.0", 0}, // build metadata is ignored
		{"v1.2.3", "1.2.3", 0},
		{"0.0.10", "0.0.9", 1},
	}
	for _, tt := range tests {
		got, err := CompareVersionStrings(tt.a, tt.b)
		if err != nil {
			t.Errorf("CompareVersionStrings(%q,%q) error = %v", tt.a, tt.b, err)
			continue
		}
		if got != tt.want {
			t.Errorf("CompareVersionStrings(%q,%q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestParseVersionRejectsGarbage(t *testing.T) {
	for _, v := range []string{"", "dev", "1.2", "1.2.3.4", "99999999999999999999.0.0", "1.0.0-be ta"} {
		if _, err := ParseVersion(v); err == nil {
			t.Errorf("ParseVersion(%q) should fail", v)
		}
	}
}

func TestSelectAssetSupportsLegacyNamesAndIgnoresChecksumFiles(t *testing.T) {
	release := &ReleaseInfo{Assets: []Asset{
		{Name: "ghex-linux-amd64.tar.gz.sha256", DownloadURL: "sum"},
		{Name: "ghex-linux-amd64.tar.gz", DownloadURL: "legacy"},
	}}
	asset, err := SelectAssetForPlatform(release, "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if asset.DownloadURL != "legacy" {
		t.Errorf("picked %q, want the legacy archive", asset.DownloadURL)
	}

	// New name wins over legacy name
	release.Assets = append(release.Assets, Asset{Name: "ghox-linux-amd64.tar.gz", DownloadURL: "new"})
	asset, _ = SelectAssetForPlatform(release, "linux", "amd64")
	if asset.DownloadURL != "new" {
		t.Errorf("picked %q, want the ghox archive", asset.DownloadURL)
	}

	// Only a signature file -> not found
	release = &ReleaseInfo{Assets: []Asset{{Name: "ghox-linux-amd64.sig"}}}
	if _, err := SelectAssetForPlatform(release, "linux", "amd64"); !errors.Is(err, ErrAssetNotFound) {
		t.Errorf("expected ErrAssetNotFound, got %v", err)
	}
}

func TestAssetAndBinaryNamesUseGhox(t *testing.T) {
	if got := GetAssetName("linux", "amd64"); got != "ghox-linux-amd64.tar.gz" {
		t.Errorf("GetAssetName = %q", got)
	}
	if DefaultBinaryName != "ghox" || DefaultRepoName != "ghox" {
		t.Errorf("defaults = %q / %q", DefaultBinaryName, DefaultRepoName)
	}
}

func TestIsSystemPathRespectsBoundaries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix system paths")
	}
	for path, want := range map[string]bool{
		"/usr/local/bin":      true,
		"/usr/local/bin/sub":  true,
		"/opt":                true,
		"/opt/tool":           true,
		"/optional":           false,
		"/binaries":           false,
		"/home/me/.local/bin": false,
	} {
		if got := isSystemPath(path); got != want {
			t.Errorf("isSystemPath(%q) = %v, want %v", path, got, want)
		}
	}
}

// ---- archive helpers ----

func makeTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

func TestExtractAcceptsNewAndLegacyBinaryNames(t *testing.T) {
	name := "ghox"
	legacy := "ghex"
	if runtime.GOOS == "windows" {
		name += ".exe"
		legacy += ".exe"
	}
	u := &Updater{BinaryName: DefaultBinaryName}

	for label, archive := range map[string]struct {
		file string
		data []byte
	}{
		"tar new":    {"ghox.tar.gz", makeTarGz(t, map[string]string{"README.md": "doc", name: "NEWBIN"})},
		"tar legacy": {"ghex.tar.gz", makeTarGz(t, map[string]string{"README.md": "doc", "dist/" + legacy: "NEWBIN"})},
		"zip new":    {"ghox.zip", makeZip(t, map[string]string{"README.md": "doc", name: "NEWBIN"})},
		"zip legacy": {"ghex.zip", makeZip(t, map[string]string{legacy: "NEWBIN"})},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, archive.file)
		if err := os.WriteFile(path, archive.data, 0644); err != nil {
			t.Fatal(err)
		}
		out, err := u.extractBinary(path, dir)
		if err != nil {
			t.Errorf("%s: extractBinary error = %v", label, err)
			continue
		}
		if filepath.Base(out) != name {
			t.Errorf("%s: extracted as %q, want %q", label, filepath.Base(out), name)
		}
		if data, _ := os.ReadFile(out); string(data) != "NEWBIN" {
			t.Errorf("%s: content = %q", label, data)
		}
	}
}

func TestExtractFailsWhenBinaryMissing(t *testing.T) {
	u := &Updater{BinaryName: DefaultBinaryName}
	dir := t.TempDir()
	path := filepath.Join(dir, "x.tar.gz")
	os.WriteFile(path, makeTarGz(t, map[string]string{"README.md": "doc"}), 0644)
	if _, err := u.extractBinary(path, dir); !errors.Is(err, ErrExtractFailed) {
		t.Errorf("expected ErrExtractFailed, got %v", err)
	}
}

// ---- full Update() flow against a fake release server ----

type fakeRelease struct {
	server *httptest.Server
	binary string
}

// newFakeRelease serves an archive for the current platform plus a checksums
// file whose behaviour is controlled by mode: "ok", "wrong", "missing-entry",
// "none" (no checksums asset) or "broken" (asset listed but returns 404).
func newFakeRelease(t *testing.T, mode string) (*ReleaseInfo, *httptest.Server) {
	t.Helper()
	name := "ghox"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	var archive []byte
	assetName := GetCurrentAssetName()
	if runtime.GOOS == "windows" {
		archive = makeZip(t, map[string]string{name: "NEW-VERSION"})
	} else {
		archive = makeTarGz(t, map[string]string{name: "NEW-VERSION"})
	}
	sum := sha256.Sum256(archive)
	good := hex.EncodeToString(sum[:])

	mux := http.NewServeMux()
	mux.HandleFunc("/archive", func(w http.ResponseWriter, r *http.Request) { w.Write(archive) })
	mux.HandleFunc("/checksums", func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "ok":
			fmt.Fprintf(w, "%s  %s\n", good, assetName)
		case "wrong":
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(make([]byte, 32)), assetName)
		case "missing-entry":
			fmt.Fprintf(w, "%s  something-else.tar.gz\n", good)
		default:
			http.NotFound(w, r)
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	release := &ReleaseInfo{TagName: "v9.9.9", Assets: []Asset{{Name: assetName, DownloadURL: server.URL + "/archive"}}}
	if mode != "none" {
		release.Assets = append(release.Assets, Asset{Name: "checksums.txt", DownloadURL: server.URL + "/checksums"})
	}
	return release, server
}

func newTestUpdater(t *testing.T) (*Updater, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "ghox")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if err := os.WriteFile(bin, []byte("OLD-VERSION"), 0755); err != nil {
		t.Fatal(err)
	}
	return &Updater{
		CurrentVersion: "0.0.1",
		RepoOwner:      DefaultRepoOwner,
		RepoName:       DefaultRepoName,
		BinaryName:     DefaultBinaryName,
		Client:         NewGitHubClient(),
		BinaryManager: &BinaryManager{
			BinaryPath: bin,
			BackupPath: filepath.Join(dir, "backup", "ghox.backup"),
		},
	}, bin
}

func TestUpdateReplacesBinaryAndKeepsBackup(t *testing.T) {
	for _, mode := range []string{"ok", "none"} {
		release, _ := newFakeRelease(t, mode)
		u, bin := newTestUpdater(t)

		if err := u.Update(release, nil); err != nil {
			t.Fatalf("[%s] Update() error = %v", mode, err)
		}
		if data, _ := os.ReadFile(bin); string(data) != "NEW-VERSION" {
			t.Errorf("[%s] binary content = %q", mode, data)
		}
		if runtime.GOOS != "windows" {
			info, _ := os.Stat(bin)
			if info.Mode().Perm()&0100 == 0 {
				t.Errorf("[%s] updated binary is not executable: %v", mode, info.Mode())
			}
			if _, err := os.Stat(bin + ".new"); err == nil {
				t.Errorf("[%s] staging file left behind", mode)
			}
		}
		if data, _ := os.ReadFile(u.BinaryManager.BackupPath); string(data) != "OLD-VERSION" {
			t.Errorf("[%s] backup content = %q", mode, data)
		}

		// Rollback restores the previous binary
		if err := u.Rollback(); err != nil {
			t.Fatalf("[%s] Rollback() error = %v", mode, err)
		}
		if data, _ := os.ReadFile(bin); string(data) != "OLD-VERSION" {
			t.Errorf("[%s] after rollback binary = %q", mode, data)
		}
	}
}

func TestUpdateRefusesWhenChecksumCannotBeVerified(t *testing.T) {
	for _, mode := range []string{"wrong", "missing-entry", "broken"} {
		release, server := newFakeRelease(t, mode)
		if mode == "broken" {
			// Listed checksums asset that cannot be fetched
			release.Assets[1].DownloadURL = server.URL + "/nope"
		}
		u, bin := newTestUpdater(t)

		err := u.Update(release, nil)
		if err == nil {
			t.Errorf("[%s] Update() must fail when the archive can't be verified", mode)
		}
		if mode == "wrong" && !errors.Is(err, ErrChecksumMismatch) {
			t.Errorf("[%s] expected ErrChecksumMismatch, got %v", mode, err)
		}
		if data, _ := os.ReadFile(bin); string(data) != "OLD-VERSION" {
			t.Errorf("[%s] binary must be untouched, got %q", mode, data)
		}
	}
}

func TestCopyFileReportsMissingSource(t *testing.T) {
	if err := copyFile(filepath.Join(t.TempDir(), "nope"), filepath.Join(t.TempDir(), "dst")); err == nil {
		t.Error("copyFile of a missing file must fail")
	}
}

func TestGetBackupPathIsAbsolute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix layout")
	}
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if p := getBackupPath(); !filepath.IsAbs(p) {
		t.Errorf("backup path %q must never be relative", p)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if got, want := getBackupPath(), filepath.Join(home, ".ghox", "backup", "ghox.backup"); got != want {
		t.Errorf("getBackupPath() = %q, want %q", got, want)
	}
}

func TestCheckForUpdateFallsBackToLegacyRepository(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/podsni/ghox/releases/latest", http.NotFound)
	mux.HandleFunc("/repos/dwirx/ghex/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tag_name":"v0.0.9","name":"old repo release"}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	u, _ := newTestUpdater(t)
	u.Client.BaseURL = server.URL
	release, hasUpdate, err := u.CheckForUpdate()
	if err != nil {
		t.Fatalf("CheckForUpdate() error = %v", err)
	}
	if release.TagName != "v0.0.9" || !hasUpdate {
		t.Errorf("release=%+v hasUpdate=%v", release, hasUpdate)
	}
}

func TestCheckForUpdateReportsMissingReleases(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	u, _ := newTestUpdater(t)
	u.Client.BaseURL = server.URL
	if _, _, err := u.CheckForUpdate(); !errors.Is(err, ErrNoReleases) {
		t.Errorf("expected ErrNoReleases, got %v", err)
	}
}

func TestReplaceWindowsStrategy(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "ghox.exe")
	staged := filepath.Join(dir, "download", "ghox.exe")
	os.MkdirAll(filepath.Dir(staged), 0755)
	os.WriteFile(current, []byte("OLD"), 0755)
	os.WriteFile(current+".old", []byte("STALE"), 0755) // leftover from an earlier update
	os.WriteFile(staged, []byte("NEW"), 0755)

	m := &BinaryManager{BinaryPath: current}
	if err := m.replaceWindows(staged); err != nil {
		t.Fatalf("replaceWindows: %v", err)
	}
	if b, _ := os.ReadFile(current); string(b) != "NEW" {
		t.Errorf("binary content = %q", b)
	}
	for _, leftover := range []string{current + ".new", current + ".old"} {
		if _, err := os.Stat(leftover); !os.IsNotExist(err) {
			t.Errorf("%s should not remain", leftover)
		}
	}
}

func TestReplaceWindowsKeepsOldBinaryWhenStagingFails(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "ghox.exe")
	os.WriteFile(current, []byte("OLD"), 0755)

	m := &BinaryManager{BinaryPath: current}
	if err := m.replaceWindows(filepath.Join(dir, "missing.exe")); err == nil {
		t.Fatal("expected an error")
	}
	if b, _ := os.ReadFile(current); string(b) != "OLD" {
		t.Errorf("old binary was lost: %q", b)
	}
}
