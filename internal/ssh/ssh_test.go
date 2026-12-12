package ssh

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func setHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func TestParseAuthOutput(t *testing.T) {
	tests := []struct {
		name   string
		output string
		ok     bool
		want   string
	}{
		{"github", "Hi podsni! You've successfully authenticated, but GitHub does not provide shell access.", true, "Successfully authenticated as podsni"},
		{"gitea", "Hi there, alice! You've successfully authenticated with the key named k, but Gitea does not provide shell access.", true, "Successfully authenticated as alice"},
		{"gitlab", "Welcome to GitLab, @bob!", true, "Successfully authenticated as bob"},
		{"bitbucket", "authenticated via ssh key.\n\nYou can use git to connect to Bitbucket. Shell access is disabled\nlogged in as carol.", true, "Successfully authenticated as carol"},
		{"codeberg without name", "Welcome to Codeberg", true, "Successfully authenticated"},
		{"denied", "git@github.com: Permission denied (publickey).", false, ""},
		{"empty", "", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, msg := ParseAuthOutput(tt.output)
			if ok != tt.ok || msg != tt.want {
				t.Errorf("ParseAuthOutput() = %v, %q; want %v, %q", ok, msg, tt.ok, tt.want)
			}
		})
	}
}

const fakeKey = "-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n"

func TestImportKeyRefusesToTruncateItself(t *testing.T) {
	setHome(t)
	dir := t.TempDir()
	key := filepath.Join(dir, "id_test")
	if err := os.WriteFile(key, []byte(fakeKey), 0600); err != nil {
		t.Fatal(err)
	}

	if err := ImportKey(key, key); err == nil {
		t.Error("importing a key onto itself must fail")
	}
	// ... also through a different spelling of the same path
	if err := ImportKey(key, filepath.Join(dir, ".", "id_test")); err == nil {
		t.Error("importing a key onto itself (cleaned path) must fail")
	}

	data, err := os.ReadFile(key)
	if err != nil || string(data) != fakeKey {
		t.Fatalf("key content was damaged: %q, %v", data, err)
	}
}

func TestImportKeyCopiesWithPrivatePermissions(t *testing.T) {
	setHome(t)
	src := filepath.Join(t.TempDir(), "src_key")
	dst := filepath.Join(t.TempDir(), "sub", "dst_key")
	if err := os.WriteFile(src, []byte(fakeKey), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ImportKey(src, dst); err != nil {
		t.Fatalf("ImportKey() error = %v", err)
	}
	data, _ := os.ReadFile(dst)
	if string(data) != fakeKey {
		t.Errorf("copied content differs: %q", data)
	}
	if runtime.GOOS == "windows" {
		return // Windows has no Unix mode bits; the ACL is set with icacls
	}
	info, _ := os.Stat(dst)
	if info.Mode().Perm() != 0600 {
		t.Errorf("imported key mode = %o, want 600", info.Mode().Perm())
	}
}

func TestGenerateKeyRefusesToOverwrite(t *testing.T) {
	setHome(t)
	key := filepath.Join(t.TempDir(), "existing")
	if err := os.WriteFile(key, []byte(fakeKey), 0600); err != nil {
		t.Fatal(err)
	}
	err := GenerateKey(key, "me@example.com")
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("GenerateKey over an existing key must fail, got %v", err)
	}
	if data, _ := os.ReadFile(key); string(data) != fakeKey {
		t.Error("existing key was modified")
	}
}

func TestListPrivateKeysOnlyReturnsKeys(t *testing.T) {
	home := setHome(t)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"id_ed25519":     fakeKey,
		"id_ed25519.pub": "ssh-ed25519 AAAA me",
		"known_hosts":    "github.com ssh-rsa AAAA",
		"config":         "Host x",
		"notes.txt":      "remember to rotate keys",
		"backup.tar":     "binary",
		"id_rsa_work":    "-----BEGIN RSA PRIVATE KEY-----\nzzz\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(sshDir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}

	keys, err := ListPrivateKeys()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, k := range keys {
		got[filepath.Base(k)] = true
	}
	if len(got) != 2 || !got["id_ed25519"] || !got["id_rsa_work"] {
		t.Errorf("ListPrivateKeys() = %v, want only id_ed25519 and id_rsa_work", got)
	}
}

func TestListPrivateKeysMissingDir(t *testing.T) {
	setHome(t)
	keys, err := ListPrivateKeys()
	if err != nil || len(keys) != 0 {
		t.Errorf("ListPrivateKeys() = %v, %v; want empty, nil", keys, err)
	}
}
