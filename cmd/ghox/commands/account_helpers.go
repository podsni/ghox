package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/podsni/ghox/internal/account"
	"github.com/podsni/ghox/internal/git"
	platformutil "github.com/podsni/ghox/internal/platform"
	"github.com/podsni/ghox/internal/ssh"
	"github.com/podsni/ghox/internal/ui"
)

// platformNeedsDomain reports whether a platform has no public default host
func platformNeedsDomain(platformType string) bool {
	return platformType == account.PlatformGitea || platformType == account.PlatformOther
}

// platformAllowsDomain reports whether a self-hosted domain makes sense
func platformAllowsDomain(platformType string) bool {
	return platformNeedsDomain(platformType) || platformType == account.PlatformGitLab
}

// promptDomain asks for a custom domain and normalizes it
// ("https://git.example.org/" -> "git.example.org"). ok is false when the
// input is invalid or a required domain was left empty.
func promptDomain(platformType, current string) (domain string, ok bool) {
	var input string
	switch {
	case platformNeedsDomain(platformType):
		if current != "" {
			input = ui.PromptWithDefault("Custom domain", current)
		} else {
			input = ui.Prompt("Custom domain (e.g., git.company.com)")
		}
	case platformType == account.PlatformGitLab:
		input = ui.PromptWithDefault("Self-hosted GitLab domain (empty = gitlab.com)", current)
	default:
		return "", true
	}

	domain = git.NormalizeHost(input)
	if domain == "" {
		if platformNeedsDomain(platformType) {
			showFailure("A custom domain is required for this platform")
			return "", false
		}
		return "", true
	}
	if err := git.ValidateHost(domain); err != nil {
		showFailure(fmt.Sprintf("Invalid domain: %v", err))
		return "", false
	}
	if domain != strings.TrimSpace(input) {
		ui.ShowInfo(fmt.Sprintf("Using domain: %s", domain))
	}
	return domain, true
}

// ensureKeyExists offers to generate an SSH key when keyPath does not exist yet.
// It returns false only when the user wanted a key and generation failed.
func ensureKeyExists(keyPath, comment string) bool {
	expanded := platformutil.ExpandPath(keyPath)
	if platformutil.FileExists(expanded) {
		return true
	}
	ui.ShowWarning(fmt.Sprintf("SSH key not found: %s", expanded))
	if !ui.Confirm("Generate a new ed25519 key there now?") {
		ui.ShowInfo("Create it later with 'ghox ssh generate' before switching to this account")
		return true
	}
	if err := ssh.GenerateKey(expanded, comment); err != nil {
		showFailure(fmt.Sprintf("Failed to generate SSH key: %v", err))
		return false
	}
	ui.ShowSuccess(fmt.Sprintf("SSH key generated: %s", expanded))
	showPublicKey(expanded)
	return true
}

// showPublicKey prints the public key so it can be added to the platform
func showPublicKey(privateKeyPath string) {
	data, err := os.ReadFile(privateKeyPath + ".pub")
	if err != nil {
		return
	}
	fmt.Println()
	ui.ShowInfo("Public key (add it to your account's SSH keys):")
	fmt.Println(strings.TrimSpace(string(data)))
	fmt.Println()
}
