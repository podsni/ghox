package account

import (
	"strings"

	"github.com/podsni/ghox/internal/config"
	"github.com/podsni/ghox/internal/git"
	"github.com/podsni/ghox/internal/platform"
)

// Scoring weights for active account detection (they add up to 100)
const (
	ScoreUserEmail     = 35 // git user.email matches
	ScoreUserName      = 20 // git user.name matches
	ScoreCredential    = 35 // the repo uses this account's SSH key or token username
	ScorePlatform      = 10 // remote host is this account's platform/domain
	MinConfidenceScore = 40 // minimum score to report an account as active

	// Kept for compatibility with older callers
	ScoreSSHKey = ScoreCredential
)

// MatchScore represents how well an account matches current context
type MatchScore struct {
	AccountName   string
	Score         int
	MatchedFields []string
	IsActive      bool
	// Ambiguous is set when another account reached the same score
	Ambiguous bool
}

// repoContext is what detection looks at in a repository
type repoContext struct {
	userName, userEmail string
	host                string
	isSSH               bool
	sshKey              string // key pinned with core.sshCommand
	credentialUser      string // username stored for host in .git-credentials
}

func loadRepoContext(repoPath string) (*repoContext, bool) {
	if !git.IsGitRepo(repoPath) {
		return nil, false
	}
	userName, userEmail, _ := git.GetCurrentUser(repoPath)
	remoteURL, _ := git.GetRemoteURL("origin", repoPath)
	if userName == "" && userEmail == "" && remoteURL == "" {
		return nil, false
	}

	ctx := &repoContext{
		userName:  userName,
		userEmail: userEmail,
		isSSH:     strings.HasPrefix(remoteURL, "git@") || strings.HasPrefix(remoteURL, "ssh://"),
	}
	if info, err := git.ParseURL(remoteURL); err == nil && info != nil {
		ctx.host = strings.ToLower(info.Host)
	}
	if ctx.isSSH {
		if key := git.KeyFromSSHCommand(git.GetLocalConfig("core.sshCommand", repoPath)); key != "" {
			ctx.sshKey = platform.NormalizePath(key)
		}
	} else if ctx.host != "" {
		ctx.credentialUser = git.CredentialUsername(ctx.host)
	}
	return ctx, true
}

// accountHost returns the host an account talks to
func accountHost(acc config.Account) string {
	platformType, domain := PlatformGitHub, ""
	if acc.Platform != nil {
		if acc.Platform.Type != "" {
			platformType = acc.Platform.Type
		}
		domain = acc.Platform.Domain
	}
	host := strings.ToLower(git.GetPlatformSSHHost(platformType, domain))
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i] // remote hosts are compared without port
	}
	return host
}

// scoreAccount scores one account against the repository context
func scoreAccount(acc config.Account, ctx *repoContext) MatchScore {
	s := MatchScore{AccountName: acc.Name}
	add := func(points int, field string) {
		s.Score += points
		s.MatchedFields = append(s.MatchedFields, field)
	}

	if acc.GitEmail != "" && strings.EqualFold(acc.GitEmail, ctx.userEmail) {
		add(ScoreUserEmail, "user.email")
	}
	if acc.GitUserName != "" && strings.EqualFold(acc.GitUserName, ctx.userName) {
		add(ScoreUserName, "user.name")
	}

	switch {
	case ctx.isSSH && acc.SSH != nil && ctx.sshKey != "" &&
		platform.NormalizePath(acc.SSH.KeyPath) == ctx.sshKey:
		add(ScoreCredential, "ssh key")
	case !ctx.isSSH && acc.Token != nil && ctx.credentialUser != "" &&
		strings.EqualFold(acc.Token.Username, ctx.credentialUser):
		add(ScoreCredential, "token")
	}

	if ctx.host != "" && accountHost(acc) == ctx.host {
		add(ScorePlatform, "platform")
	}
	return s
}

// DetectActiveWithScore returns the best matching account with confidence
// score. Only identity and credential evidence can make an account active:
// matching the platform alone (or using SSH at all) is not enough.
func (m *Manager) DetectActiveWithScore(repoPath string) (*MatchScore, error) {
	if repoPath == "" {
		repoPath = "."
	}
	ctx, ok := loadRepoContext(repoPath)
	if !ok {
		return nil, nil
	}

	var best *MatchScore
	for _, acc := range m.cfg.Accounts {
		s := scoreAccount(acc, ctx)
		if s.Score < MinConfidenceScore {
			continue
		}
		switch {
		case best == nil || s.Score > best.Score:
			copied := s
			copied.IsActive = true
			best = &copied
		case s.Score == best.Score:
			best.Ambiguous = true
		}
	}
	return best, nil
}

// DetectActive detects the currently active account for a repository.
// It returns "" when no account (or more than one, equally) matches.
func (m *Manager) DetectActive(repoPath string) (string, error) {
	best, err := m.DetectActiveWithScore(repoPath)
	if err != nil || best == nil || best.Ambiguous {
		return "", err
	}
	return best.AccountName, nil
}

// DetectActiveAccount is a convenience function
func DetectActiveAccount(cfg *config.AppConfig, repoPath string) (string, error) {
	manager := NewManager(cfg)
	return manager.DetectActive(repoPath)
}

// GetRemoteInfo returns information about the current repository's remote
type RemoteInfo struct {
	RemoteURL string
	RepoPath  string
	AuthType  string // "ssh" or "https"
	Platform  string
	Owner     string
	Repo      string
}

// GetRemoteInfo gets information about the current repository's remote
func GetRemoteInfo(repoPath string) (*RemoteInfo, error) {
	if repoPath == "" {
		repoPath = "."
	}

	remoteURL, err := git.GetRemoteURL("origin", repoPath)
	if err != nil {
		return nil, err
	}

	owner, repo, err := git.ParseRepoFromURL(remoteURL)
	if err != nil {
		return nil, err
	}

	isSSH := strings.HasPrefix(remoteURL, "git@") || strings.HasPrefix(remoteURL, "ssh://")
	authType := "https"
	if isSSH {
		authType = "ssh"
	}

	// Detect platform
	urlInfo, _ := git.ParseURL(remoteURL)
	platform := "github"
	if urlInfo != nil {
		platform = urlInfo.Platform
	}

	return &RemoteInfo{
		RemoteURL: remoteURL,
		RepoPath:  owner + "/" + repo,
		AuthType:  authType,
		Platform:  platform,
		Owner:     owner,
		Repo:      repo,
	}, nil
}
