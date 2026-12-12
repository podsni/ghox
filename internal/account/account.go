package account

import (
	"fmt"
	"strings"
	"time"

	"github.com/podsni/ghox/internal/config"
	"github.com/podsni/ghox/internal/git"
	"github.com/podsni/ghox/internal/platform"
	"github.com/podsni/ghox/internal/ssh"
)

// Manager handles account operations
type Manager struct {
	cfg *config.AppConfig
}

// NewManager creates a new account manager
func NewManager(cfg *config.AppConfig) *Manager {
	return &Manager{cfg: cfg}
}

// Add adds a new account to the configuration
func (m *Manager) Add(account config.Account) error {
	account.Name = strings.TrimSpace(account.Name)
	if account.Name == "" {
		return fmt.Errorf("account name is required")
	}

	// Check for duplicate name
	for _, a := range m.cfg.Accounts {
		if strings.EqualFold(a.Name, account.Name) {
			return fmt.Errorf("account with name '%s' already exists", account.Name)
		}
	}

	if account.Platform != nil && account.Platform.Domain != "" {
		domain := git.NormalizeHost(account.Platform.Domain)
		if err := git.ValidateHost(domain); err != nil {
			return err
		}
		platformCopy := *account.Platform
		platformCopy.Domain = domain
		account.Platform = &platformCopy
	}

	m.cfg.Accounts = append(m.cfg.Accounts, account)
	return nil
}

// Remove removes an account by name
func (m *Manager) Remove(name string) error {
	for i, a := range m.cfg.Accounts {
		if strings.EqualFold(a.Name, name) {
			m.cfg.Accounts = append(m.cfg.Accounts[:i], m.cfg.Accounts[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("account '%s' not found", name)
}

// Find finds an account by name
func (m *Manager) Find(name string) *config.Account {
	for i, a := range m.cfg.Accounts {
		if strings.EqualFold(a.Name, name) {
			return &m.cfg.Accounts[i]
		}
	}
	return nil
}

// List returns all accounts
func (m *Manager) List() []config.Account {
	return m.cfg.Accounts
}

// Update updates an existing account
func (m *Manager) Update(name string, updates config.Account) error {
	for i, a := range m.cfg.Accounts {
		if strings.EqualFold(a.Name, name) {
			m.cfg.Accounts[i] = updates
			return nil
		}
	}
	return fmt.Errorf("account '%s' not found", name)
}

// SwitchMethod represents the authentication method to use
type SwitchMethod string

const (
	MethodSSH   SwitchMethod = "ssh"
	MethodToken SwitchMethod = "token"
)

// Switch switches the current repository to use a specific account
func (m *Manager) Switch(accountName string, method SwitchMethod, repoPath string) error {
	account := m.Find(accountName)
	if account == nil {
		return fmt.Errorf("account '%s' not found", accountName)
	}

	if repoPath == "" {
		repoPath = "."
	}

	// Get current remote URL to extract owner/repo
	remoteURL, err := git.GetRemoteURL("origin", repoPath)
	if err != nil {
		return fmt.Errorf("failed to get remote URL: %w", err)
	}

	repoFullPath, err := git.RepoPathFromURL(remoteURL)
	if err != nil {
		return fmt.Errorf("failed to parse remote URL: %w", err)
	}

	// Get platform info
	platformType := "github"
	domain := ""
	if account.Platform != nil {
		platformType = account.Platform.Type
		domain = account.Platform.Domain
	}

	switch method {
	case MethodSSH:
		if account.SSH == nil {
			return fmt.Errorf("account '%s' has no SSH configuration", accountName)
		}

		// Ensure SSH key permissions
		keyPath := platform.ExpandPath(account.SSH.KeyPath)
		if err := ssh.SetKeyPermissions(keyPath); err != nil {
			return fmt.Errorf("failed to set SSH key permissions: %w", err)
		}

		if !platform.FileExists(keyPath) {
			return fmt.Errorf("SSH key not found: %s (create it with 'ghox ssh generate')", keyPath)
		}

		// Use the key for this repository only. Writing "Host github.com"
		// to ~/.ssh/config (as earlier versions did) silently changed the
		// key of every other repository on the same host.
		if err := git.SetLocalConfig("core.sshCommand", git.SSHCommandForKey(keyPath), repoPath); err != nil {
			return fmt.Errorf("failed to configure SSH key for repository: %w", err)
		}

		// Also provide the account's host alias (ssh -T git@<alias>, cloning
		// with git@<alias>:owner/repo) without touching the real host entry.
		sshHost := git.GetPlatformSSHHost(platformType, domain)
		if alias := strings.TrimSpace(account.SSH.HostAlias); alias != "" && !strings.EqualFold(alias, sshHost) {
			hostOnly := sshHost
			if i := strings.LastIndex(hostOnly, ":"); i >= 0 {
				hostOnly = hostOnly[:i]
			}
			if err := ssh.EnsureConfigBlock(alias, keyPath, hostOnly); err != nil {
				return fmt.Errorf("failed to configure SSH host alias: %w", err)
			}
		}

		// Set remote URL to SSH format
		newURL := git.BuildRemoteURL(platformType, domain, repoFullPath, true)
		if err := git.SetRemoteURL(newURL, "origin", repoPath); err != nil {
			return fmt.Errorf("failed to set remote URL: %w", err)
		}

	case MethodToken:
		if account.Token == nil {
			return fmt.Errorf("account '%s' has no token configuration", accountName)
		}

		// Set up credential store
		if err := git.EnsureCredentialStore(repoPath); err != nil {
			return fmt.Errorf("failed to set up credential store: %w", err)
		}

		// Write credentials
		host := git.HostWithoutPort(git.GetPlatformSSHHost(platformType, domain))
		if err := git.WriteCredentials(account.Token.Username, account.Token.Token, host); err != nil {
			return fmt.Errorf("failed to write credentials: %w", err)
		}

		// A key pinned by an earlier SSH switch is irrelevant over HTTPS
		if err := git.UnsetLocalConfig("core.sshCommand", repoPath); err != nil {
			return fmt.Errorf("failed to clear SSH key setting: %w", err)
		}

		// Set remote URL to HTTPS format
		newURL := git.BuildRemoteURL(platformType, domain, repoFullPath, false)
		if err := git.SetRemoteURL(newURL, "origin", repoPath); err != nil {
			return fmt.Errorf("failed to set remote URL: %w", err)
		}

	default:
		return fmt.Errorf("unknown method: %s", method)
	}

	// An account without its own identity must not inherit the previous
	// account's local user.name/user.email (git falls back to the global one)
	if account.GitUserName == "" {
		if err := git.UnsetLocalConfig("user.name", repoPath); err != nil {
			return fmt.Errorf("failed to clear user.name: %w", err)
		}
	}
	if account.GitEmail == "" {
		if err := git.UnsetLocalConfig("user.email", repoPath); err != nil {
			return fmt.Errorf("failed to clear user.email: %w", err)
		}
	}

	// Set local git identity
	if err := git.SetLocalIdentity(account.GitUserName, account.GitEmail, repoPath); err != nil {
		return fmt.Errorf("failed to set git identity: %w", err)
	}

	// Log activity
	m.LogActivity(config.ActivityLogEntry{
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
		Action:      "switch",
		AccountName: accountName,
		RepoPath:    repoFullPath,
		Method:      string(method),
		Platform:    platformType,
		Success:     true,
	})

	return nil
}

// MaxActivityLogEntries is the number of activity log entries kept in the config
const MaxActivityLogEntries = 500

// LogActivity adds an activity log entry
func (m *Manager) LogActivity(entry config.ActivityLogEntry) {
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	m.cfg.ActivityLog = append(m.cfg.ActivityLog, entry)

	// Keep the config file from growing without bound
	if extra := len(m.cfg.ActivityLog) - MaxActivityLogEntries; extra > 0 {
		m.cfg.ActivityLog = append([]config.ActivityLogEntry(nil), m.cfg.ActivityLog[extra:]...)
	}
}

// GetRecentActivity returns the most recent activity entries
func (m *Manager) GetRecentActivity(limit int) []config.ActivityLogEntry {
	if limit <= 0 || limit > len(m.cfg.ActivityLog) {
		limit = len(m.cfg.ActivityLog)
	}

	// Return most recent entries (from the end)
	start := len(m.cfg.ActivityLog) - limit
	if start < 0 {
		start = 0
	}

	result := make([]config.ActivityLogEntry, limit)
	copy(result, m.cfg.ActivityLog[start:])

	// Reverse to get most recent first
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}

	return result
}

// HostMismatch compares the host of the repository's origin with the host of
// an account. Switching rewrites origin to the account's host, so a mismatch
// (e.g. a GitLab repository and a GitHub account) usually means the wrong
// account was picked.
func (m *Manager) HostMismatch(accountName, repoPath string) (remoteHost, acctHost string, mismatch bool) {
	acc := m.Find(accountName)
	if acc == nil {
		return "", "", false
	}
	remoteURL, err := git.GetRemoteURL("origin", repoPath)
	if err != nil {
		return "", "", false
	}
	info, err := git.ParseURL(remoteURL)
	if err != nil || info == nil || info.Host == "" {
		return "", "", false
	}
	remoteHost = strings.ToLower(info.Host)
	acctHost = accountHost(*acc)
	if remoteHost == acctHost {
		return remoteHost, acctHost, false
	}
	// An SSH host alias of this account (git@github-work:...) is not a mismatch
	if acc.SSH != nil && strings.EqualFold(acc.SSH.HostAlias, remoteHost) {
		return remoteHost, acctHost, false
	}
	return remoteHost, acctHost, true
}
