package git

import (
	"fmt"
	"regexp"
	"strings"
)

// URLInfo contains parsed information from a git URL
type URLInfo struct {
	URL      string
	IsSSH    bool
	Host     string
	Owner    string
	Repo     string
	Platform string // github, gitlab, bitbucket, gitea, other
}

var (
	// scp-like syntax: user@host:owner/repo.git
	scpLikeURL = regexp.MustCompile(`^[^@/\s:]+@([^:/\s]+):(.+)$`)
	// ssh://[user@]host[:port]/owner/repo.git
	sshSchemeURL = regexp.MustCompile(`^ssh://(?:[^@/]+@)?([^/]+)/(.+)$`)
	// http(s)://[user[:pass]@]host[:port]/owner/repo.git
	httpSchemeURL = regexp.MustCompile(`^https?://(?:[^@/]+@)?([^/]+)/(.+)$`)
)

// splitRepoURL splits a git remote URL into its host and repository path
// (for example "group/sub/repo"), without the ".git" suffix.
func splitRepoURL(rawURL string) (host, repoPath string, err error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", "", fmt.Errorf("empty URL")
	}

	isHTTP := false
	var matches []string
	for i, re := range []*regexp.Regexp{scpLikeURL, sshSchemeURL, httpSchemeURL} {
		if m := re.FindStringSubmatch(rawURL); m != nil {
			matches = m
			isHTTP = i == 2
			break
		}
	}
	if matches == nil {
		return "", "", fmt.Errorf("unable to parse URL: %s", rawURL)
	}

	host = matches[1]
	repoPath = matches[2]
	if isHTTP {
		// Drop query string and fragment
		if idx := strings.IndexAny(repoPath, "?#"); idx >= 0 {
			repoPath = repoPath[:idx]
		}
	}
	repoPath = strings.Trim(repoPath, "/")
	repoPath = strings.TrimSuffix(repoPath, ".git")
	repoPath = strings.Trim(repoPath, "/")

	segments := strings.Split(repoPath, "/")
	if len(segments) < 2 {
		return "", "", fmt.Errorf("unable to parse URL: %s", rawURL)
	}
	for _, seg := range segments {
		if seg == "" {
			return "", "", fmt.Errorf("unable to parse URL: %s", rawURL)
		}
	}

	return host, repoPath, nil
}

// ParseRepoFromURL extracts owner/repo from a git URL.
// For nested paths (GitLab subgroups) owner is the first segment and repo
// is the last one; use RepoPathFromURL to get the complete path.
func ParseRepoFromURL(rawURL string) (owner, repo string, err error) {
	_, repoPath, err := splitRepoURL(rawURL)
	if err != nil {
		return "", "", err
	}
	parts := strings.Split(repoPath, "/")
	return parts[0], parts[len(parts)-1], nil
}

// RepoPathFromURL returns the complete repository path of a git URL
// (for example "group/subgroup/repo"), without the ".git" suffix.
func RepoPathFromURL(rawURL string) (string, error) {
	_, repoPath, err := splitRepoURL(rawURL)
	return repoPath, err
}

// NormalizeURL normalizes a git URL and adds .git suffix if missing
func NormalizeURL(rawURL string) (normalized string, isSSH bool, err error) {
	if strings.TrimSpace(rawURL) == "" {
		return "", false, fmt.Errorf("empty URL")
	}

	rawURL = strings.TrimSpace(rawURL)
	rawURL = strings.TrimSuffix(rawURL, "#") // Remove trailing #
	rawURL = strings.TrimRight(rawURL, "/")

	// SSH format: user@host:path or ssh://user@host/path
	if scpLikeURL.MatchString(rawURL) || strings.HasPrefix(rawURL, "ssh://") {
		if !strings.HasSuffix(rawURL, ".git") {
			rawURL += ".git"
		}
		return rawURL, true, nil
	}

	// HTTPS format
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		if !strings.HasSuffix(rawURL, ".git") {
			rawURL += ".git"
		}
		return rawURL, false, nil
	}

	return "", false, fmt.Errorf("invalid git URL format: %s", rawURL)
}

// ParseURL parses a git URL and returns detailed information
func ParseURL(rawURL string) (*URLInfo, error) {
	normalized, isSSH, err := NormalizeURL(rawURL)
	if err != nil {
		return nil, err
	}

	owner, repo, err := ParseRepoFromURL(normalized)
	if err != nil {
		return nil, err
	}

	host := detectHost(normalized)
	platform := detectPlatform(host)

	return &URLInfo{
		URL:      normalized,
		IsSSH:    isSSH,
		Host:     host,
		Owner:    owner,
		Repo:     repo,
		Platform: platform,
	}, nil
}

// detectHost extracts the host (without port) from a URL
func detectHost(rawURL string) string {
	host, _, err := splitRepoURL(rawURL)
	if err != nil {
		return ""
	}
	// Strip a port, if any
	if idx := strings.LastIndex(host, ":"); idx >= 0 && !strings.Contains(host[idx:], "]") {
		host = host[:idx]
	}
	return host
}

// detectPlatform detects the git platform from the host
func detectPlatform(host string) string {
	host = strings.ToLower(host)

	if strings.Contains(host, "github") {
		return "github"
	}
	if strings.Contains(host, "gitlab") {
		return "gitlab"
	}
	if strings.Contains(host, "bitbucket") {
		return "bitbucket"
	}
	if strings.Contains(host, "codeberg") {
		return "codeberg"
	}
	if strings.Contains(host, "gitea") {
		return "gitea"
	}

	return "other"
}

// PlatformURLConfig holds URL configuration for a platform
type PlatformURLConfig struct {
	SSHFormat   string // Format string for SSH URL (e.g., "git@%s:%s")
	HTTPSFormat string // Format string for HTTPS URL (e.g., "https://%s/%s")
	DefaultHost string // Default host for the platform
}

// platformURLConfigs holds URL configurations for each platform
var platformURLConfigs = map[string]PlatformURLConfig{
	"github": {
		SSHFormat:   "git@%s:%s",
		HTTPSFormat: "https://%s/%s",
		DefaultHost: "github.com",
	},
	"gitlab": {
		SSHFormat:   "git@%s:%s",
		HTTPSFormat: "https://%s/%s",
		DefaultHost: "gitlab.com",
	},
	"bitbucket": {
		SSHFormat:   "git@%s:%s",
		HTTPSFormat: "https://%s/%s",
		DefaultHost: "bitbucket.org",
	},
	"gitea": {
		SSHFormat:   "git@%s:%s",
		HTTPSFormat: "https://%s/%s",
		DefaultHost: "", // Gitea requires custom domain
	},
	"codeberg": {
		SSHFormat:   "git@%s:%s",
		HTTPSFormat: "https://%s/%s",
		DefaultHost: "codeberg.org",
	},
	"other": {
		SSHFormat:   "git@%s:%s",
		HTTPSFormat: "https://%s/%s",
		DefaultHost: "",
	},
}

// GetPlatformURLConfig returns URL configuration for a platform
func GetPlatformURLConfig(platform string) PlatformURLConfig {
	platform = strings.ToLower(platform)
	if config, ok := platformURLConfigs[platform]; ok {
		return config
	}
	return platformURLConfigs["other"]
}

// NormalizeHost turns what a user may type as a "domain" into a bare host
// (optionally with :port): "https://Git.Example.org/" -> "git.example.org",
// "git@git.example.org:2222" -> "git.example.org:2222".
func NormalizeHost(input string) string {
	h := strings.TrimSpace(input)
	if i := strings.Index(h, "://"); i >= 0 {
		h = h[i+3:]
	}
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	if i := strings.LastIndex(h, "@"); i >= 0 {
		h = h[i+1:]
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	return strings.TrimSuffix(h, ":")
}

// HostWithoutPort strips a ":port" suffix from a host
func HostWithoutPort(host string) string {
	if i := strings.LastIndex(host, ":"); i >= 0 && !strings.Contains(host[i:], "]") {
		return host[:i]
	}
	return host
}

// ValidateHost reports whether a normalized host looks like a usable hostname
func ValidateHost(host string) error {
	if host == "" {
		return fmt.Errorf("domain is empty")
	}
	name, port := host, ""
	if i := strings.LastIndex(host, ":"); i >= 0 {
		name, port = host[:i], host[i+1:]
		if port == "" {
			return fmt.Errorf("invalid port in %q", host)
		}
		for _, c := range port {
			if c < '0' || c > '9' {
				return fmt.Errorf("invalid port in %q", host)
			}
		}
	}
	if name == "" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "-") {
		return fmt.Errorf("invalid domain %q", host)
	}
	for _, c := range name {
		if !(c == '.' || c == '-' || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return fmt.Errorf("invalid character %q in domain %q", c, host)
		}
	}
	return nil
}

// BuildRemoteURL builds a remote URL for a given platform
func BuildRemoteURL(platform, domain, repoPath string, useSSH bool) string {
	config := GetPlatformURLConfig(platform)
	domain = NormalizeHost(domain)

	if domain == "" {
		domain = config.DefaultHost
		if domain == "" {
			domain = "github.com" // Fallback
		}
	}

	// Ensure repo path has .git suffix
	if !strings.HasSuffix(repoPath, ".git") {
		repoPath += ".git"
	}

	if useSSH {
		// scp-like syntax (git@host:path) cannot carry a port
		if strings.Contains(domain, ":") {
			return fmt.Sprintf("ssh://git@%s/%s", domain, repoPath)
		}
		return fmt.Sprintf(config.SSHFormat, domain, repoPath)
	}

	// A port in the domain is the SSH port; HTTPS uses the default port
	return fmt.Sprintf(config.HTTPSFormat, HostWithoutPort(domain), repoPath)
}

// BuildSSHRemoteURL builds an SSH remote URL for a platform
func BuildSSHRemoteURL(platform, domain, repoPath string) string {
	return BuildRemoteURL(platform, domain, repoPath, true)
}

// BuildHTTPSRemoteURL builds an HTTPS remote URL for a platform
func BuildHTTPSRemoteURL(platform, domain, repoPath string) string {
	return BuildRemoteURL(platform, domain, repoPath, false)
}

// GetDefaultDomain returns the default domain for a platform
func GetDefaultDomain(platform string) string {
	config := GetPlatformURLConfig(platform)
	return config.DefaultHost
}

// WithGitSuffix ensures a repo path has .git suffix
func WithGitSuffix(repoPath string) string {
	if strings.HasSuffix(repoPath, ".git") {
		return repoPath
	}
	return repoPath + ".git"
}

// GetPlatformSSHHost returns the SSH/HTTPS host for a platform
func GetPlatformSSHHost(platform, domain string) string {
	if domain = NormalizeHost(domain); domain != "" {
		return domain
	}

	if host := GetPlatformURLConfig(platform).DefaultHost; host != "" {
		return host
	}
	return "github.com"
}
