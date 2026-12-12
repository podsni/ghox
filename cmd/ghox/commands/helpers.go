package commands

import (
	"fmt"
	"os"

	"github.com/podsni/ghox/internal/config"
	"github.com/podsni/ghox/internal/git"
	platformutil "github.com/podsni/ghox/internal/platform"
	"github.com/podsni/ghox/internal/ssh"
	"github.com/podsni/ghox/internal/ui"
)

// PlatformInfo contains platform-specific information
type PlatformInfo struct {
	Host     string
	Name     string
	Icon     string
	Type     string
	KeysURL  string
	TokenURL string
}

// GetPlatformInfo returns platform information from account
func GetPlatformInfo(acc *config.Account) PlatformInfo {
	info := PlatformInfo{
		Host:     "github.com",
		Name:     "GitHub",
		Icon:     "🐙",
		Type:     "github",
		KeysURL:  "https://github.com/settings/keys",
		TokenURL: "https://github.com/settings/tokens",
	}

	if acc.Platform != nil {
		info.Type = acc.Platform.Type
		switch acc.Platform.Type {
		case "gitlab":
			info.Host = "gitlab.com"
			info.Name = "GitLab"
			info.Icon = "🦊"
			info.KeysURL = "https://gitlab.com/-/profile/keys"
			info.TokenURL = "https://gitlab.com/-/profile/personal_access_tokens"
		case "bitbucket":
			info.Host = "bitbucket.org"
			info.Name = "Bitbucket"
			info.Icon = "🪣"
			info.KeysURL = "https://bitbucket.org/account/settings/ssh-keys/"
			info.TokenURL = "https://bitbucket.org/account/settings/app-passwords/"
		case "gitea":
			info.Name = "Gitea"
			info.Icon = "🍵"
		case "codeberg":
			info.Host = "codeberg.org"
			info.Name = "Codeberg"
			info.Icon = "🏔️"
			info.KeysURL = "https://codeberg.org/user/settings/keys"
			info.TokenURL = "https://codeberg.org/user/settings/applications"
		}
		if domain := git.NormalizeHost(acc.Platform.Domain); domain != "" {
			info.Host = domain
			base := "https://" + domain
			switch acc.Platform.Type {
			case "gitlab":
				info.KeysURL = base + "/-/profile/keys"
				info.TokenURL = base + "/-/profile/personal_access_tokens"
			case "gitea", "codeberg":
				info.KeysURL = base + "/user/settings/keys"
				info.TokenURL = base + "/user/settings/applications"
			default:
				info.KeysURL, info.TokenURL = base, base
			}
		} else if acc.Platform.Type == "gitea" || acc.Platform.Type == "other" {
			info.KeysURL, info.TokenURL = "your server's settings page", "your server's settings page"
		}
	}

	return info
}

// exitStatus is the process exit code Execute uses when a command reported a failure
var exitStatus int

// showFailure prints an error message and marks the command as failed so the
// process exits with a non-zero status (scripts and CI rely on it).
func showFailure(message string) {
	exitStatus = 1
	ui.ShowError(message)
}

// loadConfigOrExit loads the configuration. A corrupt or unreadable config is
// fatal: continuing with a nil config would crash, and continuing with an empty
// one would overwrite the user's accounts on the next save.
func loadConfigOrExit() *config.AppConfig {
	cfg, err := config.Load()
	if err != nil {
		ui.ShowError(fmt.Sprintf("Failed to load config: %v", err))
		os.Exit(1)
	}
	return cfg
}

// ExpandKeyPath expands ~ and environment variables in a key path
func ExpandKeyPath(keyPath string) string {
	return platformutil.ExpandPath(keyPath)
}

// TestAccountSSH tests SSH connection for an account and shows result
// Returns true if test passed
func TestAccountSSH(acc *config.Account, showDetails bool) bool {
	if acc.SSH == nil {
		ui.ShowWarning("Account has no SSH configuration")
		return false
	}

	platform := GetPlatformInfo(acc)
	keyPath := acc.SSH.KeyPath
	expandedPath := ExpandKeyPath(keyPath)

	// Check if key exists
	if _, err := os.Stat(expandedPath); os.IsNotExist(err) {
		showFailure(fmt.Sprintf("SSH key not found: %s", keyPath))
		return false
	}

	// Fix permissions for ALL SSH keys
	fixedCount, _ := ssh.FixAllKeyPermissions()
	if fixedCount > 0 && showDetails {
		ui.ShowSuccess(fmt.Sprintf("Fixed permissions for %d SSH key(s)", fixedCount))
	}

	if showDetails {
		fmt.Println()
		ui.ShowInfo(fmt.Sprintf("🔑 Using key: %s", keyPath))
		ui.ShowInfo(fmt.Sprintf("🌐 Host: %s %s (%s)", platform.Icon, platform.Name, platform.Host))
		fmt.Println()
	}

	spinner := ui.NewSpinner("Testing SSH connection...")
	spinner.Start()

	ok, msg, _ := ssh.TestConnectionWithKey(platform.Host, expandedPath)
	if ok {
		spinner.StopWithSuccess("SSH connection test passed!")
		if showDetails {
			ui.ShowSuccess(fmt.Sprintf("Authenticated successfully to %s", platform.Host))
		}
		return true
	}

	spinner.StopWithError("SSH connection test failed!")

	exitStatus = 1
	if showDetails {
		fmt.Println()
		ui.ShowWarning(fmt.Sprintf("Make sure your SSH key is added to %s:", platform.Name))
		ui.ShowInfo(fmt.Sprintf("1. Copy your public key: cat %s.pub", keyPath))
		ui.ShowInfo(fmt.Sprintf("2. Add it at: %s", platform.KeysURL))
		if msg != "" {
			fmt.Println()
			fmt.Println(ui.Muted(fmt.Sprintf("Details: %s", msg)))
		}
	}
	return false
}

// TestAccountToken tests token authentication for an account and shows result
// Returns true if test passed
func TestAccountToken(acc *config.Account, showDetails bool) bool {
	if acc.Token == nil {
		ui.ShowWarning("Account has no token configuration")
		return false
	}

	platform := GetPlatformInfo(acc)

	spinner := ui.NewSpinner("Testing token authentication...")
	spinner.Start()

	domain, apiURL := "", ""
	if acc.Platform != nil {
		domain, apiURL = acc.Platform.Domain, acc.Platform.ApiUrl
	}
	ok, msg, _ := git.TestTokenAuthForPlatform(platform.Type, domain, apiURL, acc.Token.Username, acc.Token.Token)
	if ok {
		spinner.StopWithSuccess("Token authentication test passed!")
		if showDetails {
			ui.ShowInfo(fmt.Sprintf("Successfully authenticated as %s", acc.Token.Username))
		}
		return true
	}

	spinner.StopWithError("Token authentication failed!")

	exitStatus = 1
	if showDetails {
		ui.ShowWarning("Please check:")
		ui.ShowInfo("• Token has not expired")
		ui.ShowInfo("• Token has correct permissions (repo access)")
		ui.ShowInfo("• Username is correct")
		ui.ShowInfo(fmt.Sprintf("Create a new token at: %s", platform.TokenURL))
		if msg != "" {
			fmt.Println(ui.Muted(fmt.Sprintf("Details: %s", msg)))
		}
	}
	return false
}

// TestSSHKeyDirect tests an SSH key directly against a host
// Returns true if test passed
func TestSSHKeyDirect(keyPath, host string, showDetails bool) bool {
	expandedPath := ExpandKeyPath(keyPath)

	// Check if key exists
	if _, err := os.Stat(expandedPath); os.IsNotExist(err) {
		showFailure(fmt.Sprintf("SSH key not found: %s", keyPath))
		return false
	}

	// Fix permissions for ALL SSH keys
	fixedCount, _ := ssh.FixAllKeyPermissions()
	if fixedCount > 0 && showDetails {
		ui.ShowSuccess(fmt.Sprintf("Fixed permissions for %d SSH key(s)", fixedCount))
	}

	if showDetails {
		fmt.Println()
		ui.ShowInfo(fmt.Sprintf("🔑 Using key: %s", keyPath))
		ui.ShowInfo(fmt.Sprintf("🌐 Host: %s", host))
		fmt.Println()
	}

	spinner := ui.NewSpinner("Testing SSH connection...")
	spinner.Start()

	ok, msg, _ := ssh.TestConnectionWithKey(host, expandedPath)
	if ok {
		spinner.StopWithSuccess("SSH connection test passed!")
		if showDetails {
			ui.ShowSuccess(fmt.Sprintf("Authenticated successfully to %s", host))
		}
		return true
	}

	spinner.StopWithError("SSH connection test failed!")

	exitStatus = 1
	if showDetails {
		fmt.Println()
		ui.ShowWarning(fmt.Sprintf("Make sure your SSH key is added to %s:", host))
		ui.ShowInfo(fmt.Sprintf("1. Copy your public key: cat %s.pub", keyPath))
		ui.ShowInfo("2. Add it to your Git service settings")
		if msg != "" {
			fmt.Println()
			fmt.Println(ui.Muted(fmt.Sprintf("Details: %s", msg)))
		}
	}
	return false
}
