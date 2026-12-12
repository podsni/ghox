package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/podsni/ghox/internal/config"
	"github.com/podsni/ghox/internal/git"
	platformutil "github.com/podsni/ghox/internal/platform"
	"github.com/podsni/ghox/internal/ssh"
	"github.com/podsni/ghox/internal/ui"
	"github.com/spf13/cobra"
)

// NewGlobalSSHCmd creates the global SSH switch command
func NewGlobalSSHCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "global-ssh",
		Short: "Switch SSH globally",
		Long:  "Change global SSH configuration for github.com or other platforms",
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			runSwitchGlobalSSH(cfg)
		},
	}
}

// NewTestCmd creates the test connection command
func NewTestCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "test [account]",
		Short:   "Test SSH/Token connection",
		Long:    "Test SSH key and/or token authentication for an account.\nWith an account name every configured method is tested without prompts.",
		Example: "  ghox test\n  ghox test work",
		Args:    cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			if len(args) > 0 {
				runTestAccount(cfg, args[0])
				return
			}
			runTestConnection(cfg)
		},
	}
}

// runTestAccount tests every method configured for one account (non-interactive)
func runTestAccount(cfg *config.AppConfig, name string) {
	idx := findAccountIndex(cfg, name)
	if idx < 0 {
		showFailure(fmt.Sprintf("Account '%s' not found", name))
		return
	}
	acc := cfg.Accounts[idx]
	ui.ShowSection(fmt.Sprintf("Test Connection: %s", acc.Name))
	if acc.SSH == nil && acc.Token == nil {
		showFailure("Account has neither an SSH key nor a token configured")
		return
	}
	if acc.SSH != nil {
		TestAccountSSH(&acc, true)
	}
	if acc.Token != nil {
		if acc.SSH != nil {
			fmt.Println()
		}
		TestAccountToken(&acc, true)
	}
}

// NewSSHCmd creates the SSH command group
func NewSSHCmd() *cobra.Command {
	sshCmd := &cobra.Command{
		Use:   "ssh",
		Short: "SSH key management",
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			runSSHMenu(cfg)
		},
	}

	sshCmd.AddCommand(&cobra.Command{
		Use:     "generate [account]",
		Short:   "Generate a new SSH key for an account",
		Example: "  ghox ssh generate\n  ghox ssh generate work",
		Args:    cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			runGenerateSSHKey(cfg, args...)
		},
	})

	sshCmd.AddCommand(&cobra.Command{
		Use:     "import [account] [source-key]",
		Short:   "Import an existing SSH private key into ~/.ssh for an account",
		Example: "  ghox ssh import\n  ghox ssh import work /media/usb/id_ed25519",
		Args:    cobra.MaximumNArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			runImportSSHKey(cfg, args...)
		},
	})

	sshCmd.AddCommand(&cobra.Command{
		Use:   "test",
		Short: "Test SSH connection",
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			runTestConnection(cfg)
		},
	})

	sshCmd.AddCommand(&cobra.Command{
		Use:   "global",
		Short: "Switch SSH globally",
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			runSwitchGlobalSSH(cfg)
		},
	})

	sshCmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List SSH keys",
		Run: func(cmd *cobra.Command, args []string) {
			runListSSHKeys()
		},
	})

	return sshCmd
}

func runSSHMenu(cfg *config.AppConfig) {
	items := []ui.SelectorItem{
		{Title: "🔑 Generate SSH key", Description: "Create a new Ed25519 SSH key pair", Value: "generate"},
		{Title: "📥 Import SSH key", Description: "Import an existing private key", Value: "import"},
		{Title: "🌐 Switch SSH globally", Description: "Set default SSH key for github.com", Value: "global"},
		{Title: "🧪 Test connection", Description: "Test SSH authentication", Value: "test"},
		{Title: "📋 List SSH keys", Description: "Show all SSH keys in ~/.ssh", Value: "list"},
		{Title: "🔙 Back", Description: "Return to main menu", Value: "back"},
	}

	idx, err := ui.RunSelector("SSH Management", items)
	if err != nil || idx < 0 {
		return
	}

	switch items[idx].Value {
	case "generate":
		runGenerateSSHKey(cfg)
	case "import":
		runImportSSHKey(cfg)
	case "global":
		runSwitchGlobalSSH(cfg)
	case "test":
		runTestConnection(cfg)
	case "list":
		runListSSHKeys()
	case "back":
		return
	}
}

// pickAccount returns the index of the account named in args[0], or lets the
// user pick one interactively. ok is false when nothing was chosen.
func pickAccount(cfg *config.AppConfig, title string, args []string) (int, bool) {
	if len(args) > 0 && args[0] != "" {
		idx := findAccountIndex(cfg, args[0])
		if idx < 0 {
			showFailure(fmt.Sprintf("Account '%s' not found", args[0]))
			return -1, false
		}
		return idx, true
	}
	items := make([]ui.SelectorItem, len(cfg.Accounts))
	for i, acc := range cfg.Accounts {
		desc := "No SSH configured"
		if acc.SSH != nil {
			desc = acc.SSH.KeyPath
		}
		items[i] = ui.SelectorItem{Title: acc.Name, Description: desc, Value: acc.Name}
	}
	idx, err := ui.RunSelector(title, items)
	if err != nil {
		showFailure(fmt.Sprintf("Selection error: %v", err))
		return -1, false
	}
	if idx < 0 {
		ui.ShowInfo("Cancelled")
		return -1, false
	}
	return idx, true
}

func runGenerateSSHKey(cfg *config.AppConfig, args ...string) {
	if len(cfg.Accounts) == 0 {
		showFailure("No accounts configured. Add an account first ('ghox add').")
		return
	}

	idx, ok := pickAccount(cfg, "Select Account for SSH Key Generation", args)
	if !ok {
		return
	}
	acc := &cfg.Accounts[idx]
	if acc.SSH == nil {
		// Give a token-only account an SSH key
		acc.SSH = &config.SshConfig{
			KeyPath: strings.TrimSpace(ui.PromptWithDefault("SSH key path", fmt.Sprintf("~/.ssh/id_ed25519_%s", acc.Name))),
		}
		if acc.SSH.KeyPath == "" {
			showFailure("SSH key path is required")
			return
		}
	}
	generateKeyForAccount(cfg, acc)
}

// generateKeyForAccount creates acc's key, saves the account and shows the public key
func generateKeyForAccount(cfg *config.AppConfig, acc *config.Account) {
	comment := acc.GitEmail
	if comment == "" {
		comment = acc.GitUserName
	}
	if comment == "" {
		comment = acc.Name
	}

	fmt.Println()
	spinner := ui.NewSpinner("Generating SSH key...")
	spinner.Start()
	if err := ssh.GenerateKey(acc.SSH.KeyPath, comment); err != nil {
		spinner.StopWithError(fmt.Sprintf("Failed to generate key: %v", err))
		exitStatus = 1
		return
	}
	spinner.StopWithSuccess(fmt.Sprintf("Generated SSH key: %s", acc.SSH.KeyPath))

	if err := config.Save(cfg); err != nil {
		ui.ShowWarning(fmt.Sprintf("Failed to save config: %v", err))
	}
	showPublicKey(ExpandKeyPath(acc.SSH.KeyPath))
	ui.ShowInfo(fmt.Sprintf("Add it at: %s", GetPlatformInfo(acc).KeysURL))
}

func runImportSSHKey(cfg *config.AppConfig, args ...string) {
	if len(cfg.Accounts) == 0 {
		showFailure("No accounts configured. Add an account first ('ghox add').")
		return
	}

	idx, ok := pickAccount(cfg, "Select Account for SSH Key Import", args)
	if !ok {
		return
	}
	acc := &cfg.Accounts[idx]

	// Show existing SSH keys for selection
	existingKeys, _ := ssh.ListPrivateKeys()
	var srcPath string

	if len(args) > 1 {
		srcPath = args[1]
	} else if len(existingKeys) > 0 {
		keyItems := make([]ui.SelectorItem, len(existingKeys)+1)
		for i, key := range existingKeys {
			keyItems[i] = ui.SelectorItem{
				Title: key,
				Value: key,
			}
		}
		keyItems[len(existingKeys)] = ui.SelectorItem{
			Title:       "📝 Enter custom path",
			Description: "Type a new SSH key path",
			Value:       "__custom__",
		}

		keyIdx, err := ui.RunSelector("Select Source SSH Key", keyItems)
		if err != nil || keyIdx < 0 {
			ui.ShowInfo("Cancelled")
			return
		}

		if keyItems[keyIdx].Value == "__custom__" {
			srcPath = ui.Prompt("Source private key path")
		} else {
			srcPath = keyItems[keyIdx].Value
		}
	} else {
		srcPath = ui.Prompt("Source private key path")
	}

	if srcPath == "" {
		showFailure("Source path is required")
		return
	}
	if !platformutil.FileExists(ExpandKeyPath(srcPath)) {
		showFailure(fmt.Sprintf("Source key not found: %s", srcPath))
		return
	}

	// Keep only a file name: the key always lands inside ~/.ssh
	destName := filepath.Base(ui.PromptWithDefault("Destination filename", fmt.Sprintf("id_ed25519_%s", acc.Name)))
	if destName == "." || destName == ".." || destName == string(filepath.Separator) {
		showFailure("Invalid destination filename")
		return
	}
	destPath := fmt.Sprintf("~/.ssh/%s", destName)
	if _, err := os.Stat(ExpandKeyPath(destPath)); err == nil {
		if !ui.Confirm(fmt.Sprintf("%s already exists. Overwrite it?", destPath)) {
			ui.ShowInfo("Cancelled")
			return
		}
	}

	if err := ssh.ImportKey(srcPath, destPath); err != nil {
		showFailure(fmt.Sprintf("Failed to import key: %v", err))
		return
	}

	if acc.SSH == nil {
		acc.SSH = &config.SshConfig{}
	}
	acc.SSH.KeyPath = destPath

	// Ask if user wants to set as default
	host := git.HostWithoutPort(GetPlatformInfo(acc).Host)
	if ui.Confirm(fmt.Sprintf("Also make it the default key for every repository on %s (~/.ssh/config)?", host)) {
		if err := ssh.EnsureConfigBlock(host, destPath, host); err != nil {
			ui.ShowWarning(fmt.Sprintf("Failed to configure SSH: %v", err))
		} else {
			ui.ShowSuccess(fmt.Sprintf("Set as default Host %s", host))
		}
	}

	if err := config.Save(cfg); err != nil {
		ui.ShowWarning(fmt.Sprintf("Failed to save config: %v", err))
	}

	ui.ShowSuccess(fmt.Sprintf("Imported SSH key: %s", destPath))

	pubPath, err := ssh.EnsurePublicKey(destPath)
	if err == nil {
		ui.ShowInfo(fmt.Sprintf("Public key: %s", pubPath))
	}

	// Ask if user wants to test connection
	if ui.Confirm("Test SSH connection now?") {
		host := GetPlatformInfo(acc).Host

		// Expand destPath for testing
		expandedDest := ExpandKeyPath(destPath)

		// Auto-fix permissions for ALL keys
		fixedCount, _ := ssh.FixAllKeyPermissions()
		if fixedCount > 0 {
			ui.ShowInfo(fmt.Sprintf("Fixed permissions for %d SSH key(s)", fixedCount))
		}

		ui.ShowInfo(fmt.Sprintf("Testing with key: %s", destPath))
		spinner := ui.NewSpinner(fmt.Sprintf("Testing SSH connection to %s...", host))
		spinner.Start()

		ok, msg, _ := ssh.TestConnectionWithKey(host, expandedDest)
		if ok {
			spinner.StopWithSuccess(fmt.Sprintf("SSH: %s", msg))
		} else {
			spinner.StopWithError(fmt.Sprintf("SSH: %s", msg))
			exitStatus = 1
			ui.ShowWarning("Make sure your SSH key is added to your Git service:")
			ui.ShowInfo(fmt.Sprintf("1. Copy your public key: cat %s.pub", destPath))
			ui.ShowInfo("2. Add it to your Git service settings")
		}
	}
}

func runSwitchGlobalSSH(cfg *config.AppConfig) {
	if len(cfg.Accounts) == 0 {
		ui.ShowWarning("No accounts configured")
		return
	}

	var sshAccounts []config.Account
	for _, acc := range cfg.Accounts {
		if acc.SSH != nil {
			sshAccounts = append(sshAccounts, acc)
		}
	}

	if len(sshAccounts) == 0 {
		// Show available SSH keys instead
		keys, _ := ssh.ListPrivateKeys()
		if len(keys) == 0 {
			ui.ShowWarning("No SSH keys found")
			return
		}

		items := make([]ui.SelectorItem, len(keys))
		for i, key := range keys {
			items[i] = ui.SelectorItem{
				Title: key,
				Value: key,
			}
		}

		idx, err := ui.RunSelector("Select default SSH key for github.com", items)
		if err != nil || idx < 0 {
			return
		}

		if err := ssh.EnsureConfigBlock("github.com", keys[idx], "github.com"); err != nil {
			showFailure(fmt.Sprintf("Failed to configure SSH: %v", err))
			return
		}

		ui.ShowSuccess(fmt.Sprintf("Set global SSH to: %s", keys[idx]))

		// Ask to test connection
		if ui.Confirm("Test SSH connection now?") {
			// Auto-fix permissions for ALL keys
			fixedCount, _ := ssh.FixAllKeyPermissions()
			if fixedCount > 0 {
				ui.ShowInfo(fmt.Sprintf("Fixed permissions for %d SSH key(s)", fixedCount))
			}

			ui.ShowInfo(fmt.Sprintf("Testing with key: %s", keys[idx]))
			spinner := ui.NewSpinner("Testing SSH connection to github.com...")
			spinner.Start()

			ok, msg, _ := ssh.TestConnectionWithKey("github.com", keys[idx])
			if ok {
				spinner.StopWithSuccess(fmt.Sprintf("SSH: %s", msg))
			} else {
				spinner.StopWithError(fmt.Sprintf("SSH: %s", msg))
				exitStatus = 1
				ui.ShowWarning("Make sure your SSH key is added to GitHub:")
				ui.ShowInfo(fmt.Sprintf("1. Copy your public key: cat %s.pub", keys[idx]))
				ui.ShowInfo("2. Add it at: https://github.com/settings/keys")
			}
		}
		return
	}

	// Build items for selector
	items := make([]ui.SelectorItem, len(sshAccounts))
	for i, acc := range sshAccounts {
		platformName := "GitHub"
		if acc.Platform != nil {
			switch acc.Platform.Type {
			case "gitlab":
				platformName = "GitLab"
			case "bitbucket":
				platformName = "Bitbucket"
			case "gitea":
				platformName = "Gitea"
			case "codeberg":
				platformName = "Codeberg"
			}
		}
		items[i] = ui.SelectorItem{
			Title:       acc.Name,
			Description: fmt.Sprintf("%s • %s", platformName, acc.SSH.KeyPath),
			Value:       acc.Name,
		}
	}

	idx, err := ui.RunSelector("Select Account for Global SSH", items)
	if err != nil {
		showFailure(fmt.Sprintf("Selection error: %v", err))
		return
	}
	if idx < 0 {
		ui.ShowInfo("Cancelled")
		return
	}

	acc := sshAccounts[idx]

	// Get platform-specific host (a custom SSH port is kept for the test only)
	platform := GetPlatformInfo(&acc)
	sshHost := platform.Host
	host := git.HostWithoutPort(sshHost)
	platformName := platform.Name
	platformIcon := platform.Icon

	keyPath := acc.SSH.KeyPath

	// Check if key exists
	expandedPath := ExpandKeyPath(keyPath)

	if _, err := os.Stat(expandedPath); os.IsNotExist(err) {
		if ui.Confirm(fmt.Sprintf("SSH key not found at %s. Generate now?", keyPath)) {
			comment := acc.GitEmail
			if comment == "" {
				comment = acc.GitUserName
			}
			if comment == "" {
				platformType := "github"
				if acc.Platform != nil && acc.Platform.Type != "" {
					platformType = acc.Platform.Type
				}
				comment = fmt.Sprintf("%s@%s", acc.Name, platformType)
			}

			spinner := ui.NewSpinner("Generating SSH key...")
			spinner.Start()

			if err := ssh.GenerateKey(keyPath, comment); err != nil {
				spinner.StopWithError(fmt.Sprintf("Failed to generate key: %v", err))
				exitStatus = 1
				return
			}
			spinner.StopWithSuccess(fmt.Sprintf("Generated SSH key: %s", keyPath))
		} else {
			ui.ShowInfo("Aborted")
			return
		}
	}

	fmt.Println()
	if err := ssh.EnsureConfigBlock(host, keyPath, host); err != nil {
		showFailure(fmt.Sprintf("Failed to configure SSH: %v", err))
		return
	}

	ui.ShowSuccess(fmt.Sprintf("Updated ~/.ssh/config → Host %s %s (%s) using: %s", platformIcon, platformName, host, keyPath))

	// Ask to test connection
	if ui.Confirm("Test SSH connection now?") {
		// Auto-fix permissions for ALL keys
		fixedCount, _ := ssh.FixAllKeyPermissions()
		if fixedCount > 0 {
			ui.ShowInfo(fmt.Sprintf("Fixed permissions for %d SSH key(s)", fixedCount))
		}

		ui.ShowInfo(fmt.Sprintf("Testing with key: %s", keyPath))
		spinner := ui.NewSpinner(fmt.Sprintf("Testing SSH connection to %s (%s)...", platformName, host))
		spinner.Start()

		ok, msg, _ := ssh.TestConnectionWithKey(sshHost, expandedPath)
		if ok {
			spinner.StopWithSuccess(fmt.Sprintf("SSH: %s", msg))
		} else {
			spinner.StopWithError(fmt.Sprintf("SSH: %s", msg))
			exitStatus = 1
			ui.ShowWarning(fmt.Sprintf("Make sure your SSH key is added to %s:", platformName))
			ui.ShowInfo(fmt.Sprintf("1. Copy your public key: cat %s.pub", keyPath))
			ui.ShowInfo(fmt.Sprintf("2. Add it at: %s", platform.KeysURL))
		}
	}
}

func runTestConnection(cfg *config.AppConfig) {
	ui.ShowSection("Test Connection")

	// Fix permissions for ALL SSH keys first
	fixedCount, _ := ssh.FixAllKeyPermissions()
	if fixedCount > 0 {
		ui.ShowInfo(fmt.Sprintf("Fixed permissions for %d SSH key(s)", fixedCount))
	}

	// If no accounts, offer to test SSH keys directly
	if len(cfg.Accounts) == 0 {
		keys, _ := ssh.ListPrivateKeys()
		if len(keys) == 0 {
			ui.ShowWarning("No accounts or SSH keys found")
			return
		}

		ui.ShowInfo("No accounts configured. Testing SSH keys directly...")
		testSSHKeyDirectly(keys)
		return
	}

	// Build items for selector - add option to test SSH key directly
	items := make([]ui.SelectorItem, len(cfg.Accounts)+1)

	// Add "Test SSH key directly" option first
	items[0] = ui.SelectorItem{
		Title:       "🔑 Test SSH key directly",
		Description: "Select any SSH key from ~/.ssh to test",
		Value:       "__direct__",
	}

	for i, acc := range cfg.Accounts {
		methods := []string{}
		if acc.SSH != nil {
			methods = append(methods, "🔑 SSH")
		}
		if acc.Token != nil {
			methods = append(methods, "🔐 Token")
		}
		platformName := "GitHub"
		platformIcon := "🐙"
		if acc.Platform != nil {
			switch acc.Platform.Type {
			case "gitlab":
				platformName = "GitLab"
				platformIcon = "🦊"
			case "bitbucket":
				platformName = "Bitbucket"
				platformIcon = "🪣"
			case "gitea":
				platformName = "Gitea"
				platformIcon = "🍵"
			case "codeberg":
				platformName = "Codeberg"
				platformIcon = "🏔️"
			}
		}
		items[i+1] = ui.SelectorItem{
			Title:       acc.Name,
			Description: fmt.Sprintf("%s %s • %s", platformIcon, platformName, strings.Join(methods, ", ")),
			Value:       acc.Name,
		}
	}

	idx, err := ui.RunSelector("Select Account to Test", items)
	if err != nil {
		showFailure(fmt.Sprintf("Selection error: %v", err))
		return
	}
	if idx < 0 {
		ui.ShowInfo("Cancelled")
		return
	}

	// Check if user selected "Test SSH key directly"
	if items[idx].Value == "__direct__" {
		keys, _ := ssh.ListPrivateKeys()
		if len(keys) == 0 {
			ui.ShowWarning("No SSH keys found in ~/.ssh")
			return
		}
		testSSHKeyDirectly(keys)
		return
	}

	// Get the account (index is offset by 1 because of the direct test option)
	acc := cfg.Accounts[idx-1]

	// Get platform info
	host := "github.com"
	platformName := "GitHub"
	platformIcon := "🐙"
	if acc.Platform != nil {
		switch acc.Platform.Type {
		case "gitlab":
			host = "gitlab.com"
			platformName = "GitLab"
			platformIcon = "🦊"
		case "bitbucket":
			host = "bitbucket.org"
			platformName = "Bitbucket"
			platformIcon = "🪣"
		case "gitea":
			platformName = "Gitea"
			platformIcon = "🍵"
		case "codeberg":
			host = "codeberg.org"
			platformName = "Codeberg"
			platformIcon = "🏔️"
		}
		if acc.Platform.Domain != "" {
			host = acc.Platform.Domain
		}
	}

	// If both methods available, ask which to test
	if acc.SSH != nil && acc.Token != nil {
		methodItems := []ui.SelectorItem{
			{Title: "🔑 SSH", Description: "Test SSH key authentication", Value: "ssh"},
			{Title: "🔐 Token", Description: "Test Personal Access Token", Value: "token"},
			{Title: "🔄 Both", Description: "Test both methods", Value: "both"},
		}

		methodIdx, err := ui.RunSelector("Test which authentication method?", methodItems)
		if err != nil || methodIdx < 0 {
			ui.ShowInfo("Cancelled")
			return
		}

		fmt.Println()

		switch methodItems[methodIdx].Value {
		case "ssh":
			testSSHConnection(acc, host, platformName, platformIcon)
		case "token":
			testTokenConnection(acc, platformName)
		case "both":
			testSSHConnection(acc, host, platformName, platformIcon)
			fmt.Println()
			testTokenConnection(acc, platformName)
		}
		return
	}

	fmt.Println()

	if acc.SSH != nil {
		testSSHConnection(acc, host, platformName, platformIcon)
	}

	if acc.Token != nil {
		testTokenConnection(acc, platformName)
	}
}

// testSSHConnection uses helper function to test SSH connection
func testSSHConnection(acc config.Account, host, platformName, platformIcon string) {
	TestAccountSSH(&acc, true)
}

// testTokenConnection uses helper function to test token connection
func testTokenConnection(acc config.Account, platformName string) {
	TestAccountToken(&acc, true)
}

func runListSSHKeys() {
	keys, err := ssh.ListPrivateKeys()
	if err != nil {
		showFailure(fmt.Sprintf("Failed to list SSH keys: %v", err))
		return
	}

	if len(keys) == 0 {
		ui.ShowWarning("No SSH keys found in ~/.ssh")
		return
	}

	ui.ShowSection("SSH Keys")
	for _, key := range keys {
		fmt.Printf("  • %s\n", ui.Accent(key))
	}
	fmt.Println()
	ui.ShowInfo(fmt.Sprintf("Total: %d keys", len(keys)))
}

// testSSHKeyDirectly allows testing any SSH key directly without an account
func testSSHKeyDirectly(keys []string) {
	// Build items for selector
	items := make([]ui.SelectorItem, len(keys))
	for i, key := range keys {
		items[i] = ui.SelectorItem{
			Title: key,
			Value: key,
		}
	}

	idx, err := ui.RunSelector("Select SSH Key to Test", items)
	if err != nil || idx < 0 {
		ui.ShowInfo("Cancelled")
		return
	}

	selectedKey := keys[idx]

	// Select platform/host to test
	hostItems := []ui.SelectorItem{
		{Title: "🐙 GitHub", Description: "github.com", Value: "github.com"},
		{Title: "🦊 GitLab", Description: "gitlab.com", Value: "gitlab.com"},
		{Title: "🪣 Bitbucket", Description: "bitbucket.org", Value: "bitbucket.org"},
		{Title: "🏔️ Codeberg", Description: "codeberg.org", Value: "codeberg.org"},
		{Title: "🌐 Custom", Description: "Enter custom host", Value: "__custom__"},
	}

	hostIdx, err := ui.RunSelector("Select Host to Test", hostItems)
	if err != nil || hostIdx < 0 {
		ui.ShowInfo("Cancelled")
		return
	}

	host := hostItems[hostIdx].Value
	if host == "__custom__" {
		host = ui.PromptWithDefault("Enter host", "github.com")
		if host == "" {
			host = "github.com"
		}
	}

	// Use helper function
	TestSSHKeyDirect(selectedKey, host, true)
}
