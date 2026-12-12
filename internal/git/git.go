package git

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/podsni/ghox/internal/platform"
	"github.com/podsni/ghox/internal/shell"
)

// IsGitRepo checks if the given path is inside a git repository
func IsGitRepo(path string) bool {
	_, err := shell.RunInDir(path, "git", "rev-parse", "--is-inside-work-tree")
	return err == nil
}

// GetGitRoot returns the root directory of the git repository
func GetGitRoot(path string) (string, error) {
	return shell.RunInDir(path, "git", "rev-parse", "--show-toplevel")
}

// GetRemoteURL returns the URL of a remote
func GetRemoteURL(remote, path string) (string, error) {
	if remote == "" {
		remote = "origin"
	}
	if path == "" {
		path = "."
	}

	return shell.RunInDir(path, "git", "remote", "get-url", remote)
}

// SetRemoteURL sets the URL of a remote
func SetRemoteURL(remoteURL, remote, path string) error {
	if remote == "" {
		remote = "origin"
	}
	if path == "" {
		path = "."
	}

	_, err := shell.RunInDir(path, "git", "remote", "set-url", remote, remoteURL)
	return err
}

// SetLocalIdentity sets the local git user.name and user.email
func SetLocalIdentity(name, email, path string) error {
	if path == "" {
		path = "."
	}

	if name != "" {
		if _, err := shell.RunInDir(path, "git", "config", "user.name", name); err != nil {
			return fmt.Errorf("failed to set user.name: %w", err)
		}
	}

	if email != "" {
		if _, err := shell.RunInDir(path, "git", "config", "user.email", email); err != nil {
			return fmt.Errorf("failed to set user.email: %w", err)
		}
	}

	return nil
}

// SetGlobalIdentity sets the global git user.name and user.email
func SetGlobalIdentity(name, email string) error {
	if name != "" {
		if _, err := shell.Run("git", "config", "--global", "user.name", name); err != nil {
			return fmt.Errorf("failed to set global user.name: %w", err)
		}
	}

	if email != "" {
		if _, err := shell.Run("git", "config", "--global", "user.email", email); err != nil {
			return fmt.Errorf("failed to set global user.email: %w", err)
		}
	}

	return nil
}

// GetCurrentUser returns the current git user.name and user.email
func GetCurrentUser(path string) (name, email string, err error) {
	if path == "" {
		path = "."
	}

	name, _ = shell.RunInDir(path, "git", "config", "user.name")
	email, _ = shell.RunInDir(path, "git", "config", "user.email")

	return name, email, nil
}

// GetCurrentBranch returns the current branch name
func GetCurrentBranch(path string) (string, error) {
	if path == "" {
		path = "."
	}

	return shell.RunInDir(path, "git", "branch", "--show-current")
}

// RemoveCredential deletes the stored credential for username@host from the
// .git-credentials file ghox manages. It reports whether a line was removed.
func RemoveCredential(username, host string) (bool, error) {
	credPath := platform.GetGitCredentialsPath()
	data, err := os.ReadFile(credPath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var kept []string
	removed := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if u, err := url.Parse(trimmed); err == nil && u.User != nil &&
			strings.EqualFold(u.Host, host) && u.User.Username() == username {
			removed = true
			continue
		}
		kept = append(kept, trimmed)
	}
	if !removed {
		return false, nil
	}
	content := strings.Join(kept, "\n")
	if content != "" {
		content += "\n"
	}
	return true, writeFileAtomic(credPath, []byte(content), 0600)
}

// writeFileAtomic writes data via a temp file + rename in the same directory
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(perm); err != nil && !platform.IsWindows() {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// GetLocalConfig reads a key from the repository's own .git/config ("" when unset)
func GetLocalConfig(key, path string) string {
	out, err := shell.RunInDir(path, "git", "config", "--local", "--get", key)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// SetLocalConfig sets a key in the repository's own .git/config
func SetLocalConfig(key, value, path string) error {
	_, err := shell.RunInDir(path, "git", "config", "--local", key, value)
	return err
}

// UnsetLocalConfig removes a key from the repository's .git/config (no error if unset)
func UnsetLocalConfig(key, path string) error {
	if GetLocalConfig(key, path) == "" {
		return nil
	}
	_, err := shell.RunInDir(path, "git", "config", "--local", "--unset-all", key)
	return err
}

// SSHCommandForKey returns a core.sshCommand value that makes git use exactly
// this key for one repository, without touching ~/.ssh/config. Git runs it
// through a POSIX shell (also on Windows), so the path uses forward slashes
// and is double-quoted.
func SSHCommandForKey(keyPath string) string {
	p := filepath.ToSlash(keyPath)
	r := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`")
	return "ssh -i \"" + r.Replace(p) + "\" -o IdentitiesOnly=yes"
}

// KeyFromSSHCommand extracts the -i key path from a core.sshCommand value
func KeyFromSSHCommand(cmd string) string {
	fields := splitShellWords(cmd)
	for i, f := range fields {
		if f == "-i" && i+1 < len(fields) {
			return fields[i+1]
		}
		if strings.HasPrefix(f, "-i") && len(f) > 2 {
			return f[2:]
		}
	}
	return ""
}

// splitShellWords splits a simple shell command line honoring quotes and backslash escapes
func splitShellWords(s string) []string {
	var words []string
	var cur strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, c := range s {
		switch {
		case escaped:
			cur.WriteRune(c)
			escaped = false
		case c == '\\' && quote != '\'':
			escaped = true
			inWord = true
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				cur.WriteRune(c)
			}
		case c == '"' || c == '\'':
			quote = c
			inWord = true
		case c == ' ' || c == '\t':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words
}

// CredentialUsername returns the username stored for host in the
// .git-credentials file ghox manages ("" when there is none)
func CredentialUsername(host string) string {
	data, err := os.ReadFile(platform.GetGitCredentialsPath())
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		u, err := url.Parse(strings.TrimSpace(line))
		if err != nil || u.User == nil || !strings.EqualFold(u.Host, host) {
			continue
		}
		return u.User.Username()
	}
	return ""
}

// EnsureCredentialStore sets up the git credential store for the repository at path
func EnsureCredentialStore(path string) error {
	if path == "" {
		path = "."
	}
	_, err := shell.RunInDir(path, "git", "config", "credential.helper", CredentialHelperValue(platform.GetGitCredentialsPath()))
	return err
}

// CredentialHelperValue returns the credential.helper value that makes git read
// the same credentials file ghox writes. Git looks up ~/.git-credentials via
// $HOME, which on Windows (Git Bash, MSYS, CI) can differ from %USERPROFILE%,
// so the file is passed explicitly. Git runs helpers through a POSIX shell, so
// backslashes are turned into forward slashes (Git for Windows accepts
// C:/Users/...) and the path is double-quoted for spaces.
func CredentialHelperValue(credPath string) string {
	p := filepath.ToSlash(credPath)
	r := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`")
	return "store --file \"" + r.Replace(p) + "\""
}

// credentialHost returns the host of a git-credentials line, or "" if it can't be parsed
func credentialHost(line string) string {
	u, err := url.Parse(line)
	if err != nil {
		return ""
	}
	return u.Host
}

// UpdateCredentialLines returns the contents of a .git-credentials file with
// the credential for host replaced (or added). Credentials for other hosts
// are preserved untouched.
func UpdateCredentialLines(existing, username, token, host string) string {
	var kept []string
	for _, line := range strings.Split(existing, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.EqualFold(credentialHost(line), host) {
			continue
		}
		kept = append(kept, line)
	}

	cred := url.URL{
		Scheme: "https",
		User:   url.UserPassword(username, token),
		Host:   host,
	}
	kept = append(kept, cred.String())
	return strings.Join(kept, "\n") + "\n"
}

// WriteCredentials writes credentials to ~/.git-credentials
func WriteCredentials(username, token, host string) error {
	if host == "" {
		host = "github.com"
	}

	credPath := platform.GetGitCredentialsPath()

	// Read existing credentials
	var existing string
	data, err := os.ReadFile(credPath)
	if err == nil {
		existing = string(data)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to read %s: %w", credPath, err)
	}

	content := UpdateCredentialLines(existing, username, token, host)

	// Write atomically so a crash can't leave a truncated credentials file
	tmp, err := os.CreateTemp(filepath.Dir(credPath), ".git-credentials-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0600); err != nil && !platform.IsWindows() {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, credPath); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// tokenAPIClient is the HTTP client used for token checks
var tokenAPIClient = &http.Client{Timeout: 15 * time.Second}

// TokenAPIBase returns the API base URL used to validate a token for a platform.
// apiURL (if set) overrides everything; domain selects a self-hosted instance.
func TokenAPIBase(platformType, domain, apiURL string) string {
	if apiURL != "" {
		return strings.TrimRight(apiURL, "/")
	}
	// A port in the domain is the SSH port; the API is served over HTTPS
	domain = HostWithoutPort(NormalizeHost(domain))
	switch strings.ToLower(platformType) {
	case "gitlab":
		if domain == "" {
			domain = "gitlab.com"
		}
		return "https://" + domain + "/api/v4"
	case "bitbucket":
		return "https://api.bitbucket.org/2.0"
	case "codeberg":
		if domain == "" {
			domain = "codeberg.org"
		}
		return "https://" + domain + "/api/v1"
	case "gitea", "other":
		if domain == "" {
			domain = "gitea.com"
		}
		return "https://" + domain + "/api/v1"
	default: // github
		if domain == "" || domain == "github.com" {
			return "https://api.github.com"
		}
		return "https://" + domain + "/api/v3"
	}
}

// TestTokenAuth tests token authentication against the GitHub API
func TestTokenAuth(username, token string) (bool, string, error) {
	return TestTokenAuthForPlatform("github", "", "", username, token)
}

// TestTokenAuthForPlatform tests token authentication against a platform API
func TestTokenAuthForPlatform(platformType, domain, apiURL, username, token string) (bool, string, error) {
	return testTokenAuth(tokenAPIClient, TokenAPIBase(platformType, domain, apiURL)+"/user", platformType, username, token)
}

func testTokenAuth(client *http.Client, endpoint, platformType, username, token string) (bool, string, error) {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return false, "invalid API URL", err
	}
	req.Header.Set("User-Agent", "ghox")
	if strings.EqualFold(platformType, "gitlab") {
		req.Header.Set("PRIVATE-TOKEN", token)
	} else {
		req.SetBasicAuth(username, token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return false, "network error", err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode == http.StatusOK {
		return true, "HTTP 200 OK", nil
	}
	return false, fmt.Sprintf("HTTP %d", resp.StatusCode), nil
}

// GetConfigList returns all git configuration
func GetConfigList() (string, error) {
	return shell.Run("git", "config", "--list")
}
