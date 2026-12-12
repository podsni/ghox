package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/podsni/ghox/internal/account"
	"github.com/podsni/ghox/internal/config"
	"github.com/podsni/ghox/internal/git"
	"github.com/podsni/ghox/internal/ssh"
	"github.com/podsni/ghox/internal/ui"
	"github.com/spf13/cobra"
)

// NewListCmd creates the list command
func NewListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all configured accounts",
		Run: func(cmd *cobra.Command, args []string) {
			runList()
		},
	}
}

// NewStatusCmd creates the status command
func NewStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show current repository status",
		Run: func(cmd *cobra.Command, args []string) {
			runStatus()
		},
	}
}

// NewSwitchCmd creates the switch command
func NewSwitchCmd() *cobra.Command {
	var method string
	var force bool
	cmd := &cobra.Command{
		Use:   "switch [account]",
		Short: "Switch this repository to an account",
		Long: `Switch the current repository to an account: sets the local git
user.name/user.email, rewrites the origin URL (SSH or HTTPS) and configures
the SSH key (core.sshCommand) or token (credential store) for this repository
only. Without an account name an interactive selector is shown.`,
		Example: "  ghox switch work\n  ghox switch work --method token",
		Args:    cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if method != "" && method != "ssh" && method != "token" {
				showFailure(fmt.Sprintf("Invalid --method %q (use ssh or token)", method))
				return
			}
			if len(args) > 0 {
				switchForce = force
				runSwitchTo(args[0], method)
			} else {
				runSwitch()
			}
		},
	}
	cmd.Flags().StringVarP(&method, "method", "m", "", "authentication method: ssh or token (default: ssh when configured)")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "switch even if origin is on a different host than the account")
	return cmd
}

// switchForce is set by "switch --force"
var switchForce bool

// confirmHostChange guards against pointing origin at another host by
// accident. Interactive runs ask; "switch <name>" needs --force.
func confirmHostChange(manager *account.Manager, name, repoPath string, interactive bool) bool {
	remoteHost, acctHost, mismatch := manager.HostMismatch(name, repoPath)
	if !mismatch {
		return true
	}
	ui.ShowWarning(fmt.Sprintf("origin is on %s but account '%s' uses %s; switching would point origin at %s", remoteHost, name, acctHost, acctHost))
	if interactive {
		return ui.Confirm("Switch anyway?")
	}
	if switchForce {
		return true
	}
	showFailure("Not switched (use --force to switch anyway)")
	return false
}

// NewAddCmd creates the add command
func NewAddCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add",
		Short: "Add a new account",
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			runAddAccount(cfg)
		},
	}
}

// NewRemoveCmd creates the remove command
func NewRemoveCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "remove [account]",
		Short: "Remove an account",
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			removeSkipConfirm = yes
			runRemoveAccount(cfg, args...)
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// removeSkipConfirm is set by "remove --yes"
var removeSkipConfirm bool

// NewEditCmd creates the edit command
func NewEditCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "edit [account]",
		Short: "Edit an account",
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			cfg := loadConfigOrExit()
			runEditAccount(cfg, args...)
		},
	}
}

func runStatus() {
	cfg := loadConfigOrExit()
	cwd, _ := os.Getwd()

	if !git.IsGitRepo(cwd) {
		showFailure("Not in a git repository")
		return
	}

	fmt.Println()
	fmt.Println(ui.Primary("📊 Repository Status"))
	ui.ShowSeparator()

	manager := account.NewManager(cfg)

	// Use enhanced detection with scoring
	matchScore, _ := manager.DetectActiveWithScore(cwd)
	remoteInfo, _ := account.GetRemoteInfo(cwd)
	userName, userEmail, _ := git.GetCurrentUser(cwd)
	branch, _ := git.GetCurrentBranch(cwd)

	if remoteInfo != nil {
		// Show platform with icon
		platformDisplay := account.GetPlatformDisplay(remoteInfo.Platform, "")
		ui.ShowKeyValue("Repository", remoteInfo.RepoPath)
		ui.ShowKeyValue("Remote URL", remoteInfo.RemoteURL)
		ui.ShowKeyValue("Auth Type", strings.ToUpper(remoteInfo.AuthType))
		ui.ShowKeyValue("Platform", platformDisplay)
	}

	fmt.Println()
	fmt.Println(ui.Primary("👤 Git Identity"))
	ui.ShowSeparator()
	ui.ShowKeyValue("Name", userName)
	ui.ShowKeyValue("Email", userEmail)

	fmt.Println()
	fmt.Println(ui.Primary("🔐 Active Account"))
	ui.ShowSeparator()
	if matchScore != nil && matchScore.IsActive && matchScore.Ambiguous {
		ui.ShowWarning("Several accounts match this repository equally; run 'ghox switch <account>' to pick one")
	} else if matchScore != nil && matchScore.IsActive {
		ui.ShowKeyValue("Account", ui.Success(matchScore.AccountName))
		ui.ShowKeyValue("Confidence", fmt.Sprintf("%d%% (%s)", matchScore.Score, strings.Join(matchScore.MatchedFields, ", ")))
	} else {
		ui.ShowWarning("No matching account detected")
		if userName != "" || userEmail != "" {
			ui.ShowInfo(fmt.Sprintf("Current identity: %s <%s>", userName, userEmail))
		}
	}

	if branch != "" {
		fmt.Println()
		fmt.Println(ui.Primary("🌿 Current Branch"))
		ui.ShowSeparator()
		ui.ShowKeyValue("Branch", branch)
	}
}

func runList() {
	cfg, err := config.Load()
	if err != nil {
		showFailure(fmt.Sprintf("Failed to load config: %v", err))
		return
	}

	if len(cfg.Accounts) == 0 {
		fmt.Println()
		fmt.Println(ui.RenderEmptyAccountList())
		return
	}

	fmt.Println()
	fmt.Println(ui.Primary("📋 Configured Accounts"))
	ui.ShowSeparator()

	manager := account.NewManager(cfg)
	cwd, _ := os.Getwd()
	activeAccount, _ := manager.DetectActive(cwd)

	// Build health status map
	healthStatuses := make(map[string]*config.HealthStatus)
	for i := range cfg.HealthChecks {
		healthStatuses[cfg.HealthChecks[i].AccountName] = &cfg.HealthChecks[i]
	}

	// Render enhanced table
	fmt.Println()
	fmt.Print(ui.RenderAccountTable(cfg.Accounts, activeAccount, healthStatuses))

	fmt.Println()
	fmt.Println(ui.RenderAccountSummary(len(cfg.Accounts), activeAccount))
}

func runSwitch() {
	cfg, err := config.Load()
	if err != nil {
		showFailure(fmt.Sprintf("Failed to load config: %v", err))
		return
	}

	cwd, _ := os.Getwd()
	if !git.IsGitRepo(cwd) {
		showFailure("Not in a git repository")
		return
	}

	if len(cfg.Accounts) == 0 {
		ui.ShowWarning("No accounts configured")
		return
	}

	// Build account items for selector with platform icons
	manager := account.NewManager(cfg)
	activeAccount, _ := manager.DetectActive(cwd)

	items := make([]ui.SelectorItem, len(cfg.Accounts))
	for i, acc := range cfg.Accounts {
		methods := []string{}
		if acc.SSH != nil {
			methods = append(methods, "🔑SSH")
		}
		if acc.Token != nil {
			methods = append(methods, "🔐Token")
		}

		// Get platform icon
		platformType := account.PlatformGitHub
		if acc.Platform != nil && acc.Platform.Type != "" {
			platformType = acc.Platform.Type
		}
		platformIcon := account.GetPlatformIcon(platformType)

		desc := platformIcon + " " + strings.Join(methods, " ")
		if acc.Name == activeAccount {
			desc = "✓ ACTIVE • " + desc
		}

		items[i] = ui.SelectorItem{
			Title:       acc.Name,
			Description: desc,
			Value:       acc.Name,
		}
	}

	// Run interactive selector
	idx, err := ui.RunSelector("Select Account (↑/k ↓/j to navigate, enter/l to select)", items)
	if err != nil {
		showFailure(fmt.Sprintf("Selection error: %v", err))
		return
	}

	if idx < 0 {
		ui.ShowInfo("Cancelled")
		return
	}

	acc := cfg.Accounts[idx]
	if !confirmHostChange(manager, acc.Name, cwd, true) {
		ui.ShowInfo("Cancelled")
		return
	}

	// Select method if both available
	method := account.MethodSSH
	if acc.SSH != nil && acc.Token != nil {
		methodStr, err := ui.SelectMethodInteractive(acc.SSH != nil, acc.Token != nil)
		if err != nil {
			showFailure(fmt.Sprintf("Selection error: %v", err))
			return
		}
		if methodStr == "" {
			ui.ShowInfo("Cancelled")
			return
		}
		if methodStr == "token" {
			method = account.MethodToken
		}
	} else if acc.Token != nil {
		method = account.MethodToken
	}

	if err := manager.Switch(acc.Name, method, cwd); err != nil {
		showFailure(fmt.Sprintf("Failed to switch account: %v", err))
		return
	}

	if err := config.Save(cfg); err != nil {
		ui.ShowWarning(fmt.Sprintf("Failed to save config: %v", err))
	}

	ui.ShowSuccess(fmt.Sprintf("Switched to account: %s (%s)", acc.Name, method))
}

func runSwitchTo(accountName, requestedMethod string) {
	cfg, err := config.Load()
	if err != nil {
		showFailure(fmt.Sprintf("Failed to load config: %v", err))
		return
	}

	cwd, _ := os.Getwd()
	if !git.IsGitRepo(cwd) {
		showFailure("Not in a git repository")
		return
	}

	manager := account.NewManager(cfg)
	acc := manager.Find(accountName)
	if acc == nil {
		showFailure(fmt.Sprintf("Account '%s' not found", accountName))
		return
	}

	method := account.MethodSSH
	switch requestedMethod {
	case "token":
		method = account.MethodToken
	case "ssh":
	default:
		if acc.SSH == nil && acc.Token != nil {
			method = account.MethodToken
		}
	}
	if method == account.MethodSSH && acc.SSH == nil {
		showFailure(fmt.Sprintf("Account '%s' has no SSH key configured", acc.Name))
		return
	}
	if method == account.MethodToken && acc.Token == nil {
		showFailure(fmt.Sprintf("Account '%s' has no token configured", acc.Name))
		return
	}
	if !confirmHostChange(manager, acc.Name, cwd, false) {
		return
	}

	if err := manager.Switch(acc.Name, method, cwd); err != nil {
		showFailure(fmt.Sprintf("Failed to switch account: %v", err))
		return
	}

	if err := config.Save(cfg); err != nil {
		ui.ShowWarning(fmt.Sprintf("Failed to save config: %v", err))
	}

	ui.ShowSuccess(fmt.Sprintf("Switched to account: %s (%s)", acc.Name, method))
	if remoteURL, err := git.GetRemoteURL("origin", cwd); err == nil {
		ui.ShowInfo(fmt.Sprintf("origin → %s", remoteURL))
	}
}

func runAddAccount(cfg *config.AppConfig) {
	ui.ShowSection("Add Account")

	name := strings.TrimSpace(ui.Prompt("Account label (e.g., work, personal)"))
	if name == "" {
		showFailure("Account name is required")
		return
	}

	// Validate for duplicate name early
	validator := account.NewDuplicateValidator(cfg.Accounts)
	if validator.CheckNameDuplicate(name) {
		showFailure(fmt.Sprintf("Account with name '%s' already exists", name))
		return
	}

	gitUserName := ui.Prompt("Git user.name (optional)")
	gitEmail := ui.Prompt("Git user.email (optional)")

	// Interactive platform selection with icons
	platformItems := []ui.SelectorItem{
		{Title: account.IconGitHub + " GitHub", Description: "github.com", Value: account.PlatformGitHub},
		{Title: account.IconGitLab + " GitLab", Description: "gitlab.com", Value: account.PlatformGitLab},
		{Title: account.IconBitbucket + " Bitbucket", Description: "bitbucket.org", Value: account.PlatformBitbucket},
		{Title: account.IconGitea + " Gitea", Description: "Self-hosted Gitea", Value: account.PlatformGitea},
		{Title: account.IconCodeberg + " Codeberg", Description: "codeberg.org", Value: account.PlatformCodeberg},
		{Title: account.IconOther + " Other", Description: "Other Git platform", Value: account.PlatformOther},
	}

	platformIdx, err := ui.RunSelector("Select Platform", platformItems)
	if err != nil {
		showFailure(fmt.Sprintf("Selection error: %v", err))
		return
	}
	if platformIdx < 0 {
		ui.ShowInfo("Cancelled")
		return
	}

	platformType := platformItems[platformIdx].Value

	// Prompt for custom domain if needed
	customDomain, ok := promptDomain(platformType, "")
	if !ok {
		return
	}

	// Interactive method selection
	methodItems := []ui.SelectorItem{
		{Title: "🔑 SSH only", Description: "Use SSH key authentication", Value: "1"},
		{Title: "🔐 Token only", Description: "Use Personal Access Token", Value: "2"},
		{Title: "🔑🔐 Both", Description: "Configure both SSH and Token", Value: "3"},
	}

	methodIdx, err := ui.RunSelector("Select Authentication Method", methodItems)
	if err != nil {
		showFailure(fmt.Sprintf("Selection error: %v", err))
		return
	}
	if methodIdx < 0 {
		ui.ShowInfo("Cancelled")
		return
	}

	methodChoice := methodItems[methodIdx].Value

	acc := config.Account{
		Name:        name,
		GitUserName: gitUserName,
		GitEmail:    gitEmail,
		Platform:    &config.PlatformConfig{Type: platformType, Domain: customDomain},
	}

	if methodChoice == "1" || methodChoice == "3" {
		// Show existing SSH keys for selection
		keys, _ := ssh.ListPrivateKeys()
		if len(keys) > 0 {
			fmt.Println()
			ui.ShowInfo("Existing SSH keys found. Select one or enter a new path:")

			keyItems := make([]ui.SelectorItem, len(keys)+1)
			for i, key := range keys {
				keyItems[i] = ui.SelectorItem{
					Title: key,
					Value: key,
				}
			}
			keyItems[len(keys)] = ui.SelectorItem{
				Title:       "📝 Enter custom path",
				Description: "Type a new SSH key path",
				Value:       "__custom__",
			}

			keyIdx, err := ui.RunSelector("Select SSH Key", keyItems)
			if err != nil {
				showFailure(fmt.Sprintf("Selection error: %v", err))
				return
			}
			if keyIdx < 0 {
				ui.ShowInfo("Cancelled")
				return
			}
			{
				selectedKey := keyItems[keyIdx].Value

				// Check for SSH key duplicate
				if selectedKey != "__custom__" {
					if conflictAcc := validator.CheckSSHKeyDuplicate(selectedKey); conflictAcc != nil {
						ui.ShowWarning(fmt.Sprintf("SSH key is already used by account '%s'", conflictAcc.Name))
						if !ui.Confirm("Continue anyway?") {
							ui.ShowInfo("Cancelled")
							return
						}
					}
				}

				if selectedKey == "__custom__" {
					acc.SSH = &config.SshConfig{
						KeyPath:   ui.PromptWithDefault("SSH key path", fmt.Sprintf("~/.ssh/id_ed25519_%s", name)),
						HostAlias: ui.PromptWithDefault("SSH host alias", fmt.Sprintf("%s-%s", platformType, name)),
					}
				} else {
					acc.SSH = &config.SshConfig{
						KeyPath:   selectedKey,
						HostAlias: ui.PromptWithDefault("SSH host alias", fmt.Sprintf("%s-%s", platformType, name)),
					}
				}
			}
		} else {
			acc.SSH = &config.SshConfig{
				KeyPath:   ui.PromptWithDefault("SSH key path", fmt.Sprintf("~/.ssh/id_ed25519_%s", name)),
				HostAlias: ui.PromptWithDefault("SSH host alias", fmt.Sprintf("%s-%s", platformType, name)),
			}
		}
	}

	if acc.SSH != nil {
		acc.SSH.KeyPath = strings.TrimSpace(acc.SSH.KeyPath)
		if acc.SSH.KeyPath == "" {
			showFailure("SSH key path is required")
			return
		}
		comment := gitEmail
		if comment == "" {
			comment = name
		}
		if !ensureKeyExists(acc.SSH.KeyPath, comment) {
			return
		}
	}

	if methodChoice == "2" || methodChoice == "3" {
		username := ui.Prompt(fmt.Sprintf("%s username", account.GetPlatformName(platformType)))
		if username == "" {
			showFailure("Username is required for token authentication")
			return
		}

		// Check for token username duplicate
		if conflictAcc := validator.CheckTokenDuplicate(username, platformType); conflictAcc != nil {
			ui.ShowWarning(fmt.Sprintf("Token username '%s' is already used by account '%s' on %s",
				username, conflictAcc.Name, platformType))
			if !ui.Confirm("Continue anyway?") {
				ui.ShowInfo("Cancelled")
				return
			}
		}

		token := ui.PromptPassword("Personal Access Token")
		if token == "" {
			showFailure("Token is required for token authentication")
			return
		}
		acc.Token = &config.TokenConfig{
			Username: username,
			Token:    token,
		}
	}

	// Check for email duplicate
	if gitEmail != "" {
		if conflictAcc := validator.CheckEmailDuplicate(gitEmail, platformType); conflictAcc != nil {
			ui.ShowWarning(fmt.Sprintf("Email '%s' is already used by account '%s' on %s",
				gitEmail, conflictAcc.Name, platformType))
		}
	}

	manager := account.NewManager(cfg)
	if err := manager.Add(acc); err != nil {
		showFailure(fmt.Sprintf("Failed to add account: %v", err))
		return
	}

	if err := config.Save(cfg); err != nil {
		showFailure(fmt.Sprintf("Failed to save config: %v", err))
		return
	}

	ui.ShowSuccess(fmt.Sprintf("Account '%s' added successfully", name))
}

// findAccountIndex returns the index of the account with the given name
// (case-insensitive), or -1.
func findAccountIndex(cfg *config.AppConfig, name string) int {
	for i, acc := range cfg.Accounts {
		if strings.EqualFold(acc.Name, name) {
			return i
		}
	}
	return -1
}

// runEditAccount edits an account; an optional account name skips the selector.
func runEditAccount(cfg *config.AppConfig, preselect ...string) {
	if len(cfg.Accounts) == 0 {
		ui.ShowWarning("No accounts to edit")
		return
	}

	// Build items for selector
	items := make([]ui.SelectorItem, len(cfg.Accounts))
	for i, acc := range cfg.Accounts {
		desc := ""
		if acc.GitEmail != "" {
			desc = acc.GitEmail
		}
		items[i] = ui.SelectorItem{
			Title:       acc.Name,
			Description: desc,
			Value:       acc.Name,
		}
	}

	idx := -1
	if len(preselect) > 0 && preselect[0] != "" {
		if idx = findAccountIndex(cfg, preselect[0]); idx < 0 {
			showFailure(fmt.Sprintf("Account '%s' not found", preselect[0]))
			return
		}
	} else {
		var err error
		idx, err = ui.RunSelector("Select Account to Edit", items)
		if err != nil {
			showFailure(fmt.Sprintf("Selection error: %v", err))
			return
		}
		if idx < 0 {
			ui.ShowInfo("Cancelled")
			return
		}
	}

	acc := &cfg.Accounts[idx]

	fmt.Println()
	newName := strings.TrimSpace(ui.PromptWithDefault("Account label", acc.Name))
	if newName == "" {
		showFailure("Account name is required")
		return
	}
	if !strings.EqualFold(newName, acc.Name) && findAccountIndex(cfg, newName) >= 0 {
		showFailure(fmt.Sprintf("Account with name '%s' already exists", newName))
		return
	}
	if newName != acc.Name {
		// Keep stored health results attached to the renamed account
		for i := range cfg.HealthChecks {
			if strings.EqualFold(cfg.HealthChecks[i].AccountName, acc.Name) {
				cfg.HealthChecks[i].AccountName = newName
			}
		}
	}
	acc.Name = newName
	acc.GitUserName = strings.TrimSpace(ui.PromptWithDefault("Git user.name", acc.GitUserName))
	acc.GitEmail = strings.TrimSpace(ui.PromptWithDefault("Git user.email", acc.GitEmail))

	platformType := account.PlatformGitHub
	if acc.Platform != nil && acc.Platform.Type != "" {
		platformType = acc.Platform.Type
	}
	if platformAllowsDomain(platformType) {
		current := ""
		if acc.Platform != nil {
			current = acc.Platform.Domain
		}
		domain, ok := promptDomain(platformType, current)
		if !ok {
			return
		}
		if acc.Platform == nil {
			acc.Platform = &config.PlatformConfig{Type: platformType}
		}
		acc.Platform.Domain = domain
	}

	if acc.SSH != nil {
		keyPath := strings.TrimSpace(ui.PromptWithDefault("SSH key path", acc.SSH.KeyPath))
		if keyPath == "" {
			showFailure("SSH key path is required")
			return
		}
		if keyPath != acc.SSH.KeyPath {
			if !ensureKeyExists(keyPath, acc.Name) {
				return
			}
			ui.ShowInfo("Repositories already switched to this account keep the old key until you run 'ghox switch' in them again")
		}
		acc.SSH.KeyPath = keyPath
	}

	if acc.Token != nil {
		if username := strings.TrimSpace(ui.PromptWithDefault("Token username", acc.Token.Username)); username != "" {
			acc.Token.Username = username
		}
		if token := ui.PromptPassword("New token (leave empty to keep the current one)"); token != "" {
			acc.Token.Token = token
		}
	}

	if err := config.Save(cfg); err != nil {
		showFailure(fmt.Sprintf("Failed to save config: %v", err))
		return
	}

	ui.ShowSuccess(fmt.Sprintf("Account '%s' updated", acc.Name))
}

// runRemoveAccount removes an account; an optional account name skips the selector.
func runRemoveAccount(cfg *config.AppConfig, preselect ...string) {
	if len(cfg.Accounts) == 0 {
		ui.ShowWarning("No accounts to remove")
		return
	}

	// Build items for selector
	items := make([]ui.SelectorItem, len(cfg.Accounts))
	for i, acc := range cfg.Accounts {
		desc := ""
		if acc.GitEmail != "" {
			desc = acc.GitEmail
		}
		items[i] = ui.SelectorItem{
			Title:       acc.Name,
			Description: desc,
			Value:       acc.Name,
		}
	}

	idx := -1
	if len(preselect) > 0 && preselect[0] != "" {
		if idx = findAccountIndex(cfg, preselect[0]); idx < 0 {
			showFailure(fmt.Sprintf("Account '%s' not found", preselect[0]))
			return
		}
	} else {
		var err error
		idx, err = ui.RunSelector("Select Account to Remove", items)
		if err != nil {
			showFailure(fmt.Sprintf("Selection error: %v", err))
			return
		}
		if idx < 0 {
			ui.ShowInfo("Cancelled")
			return
		}
	}

	acc := cfg.Accounts[idx]
	fmt.Println()
	if !removeSkipConfirm && !ui.StdinIsTerminal() {
		showFailure(fmt.Sprintf("Not removing '%s': no terminal to confirm (pass --yes)", acc.Name))
		return
	}
	if !removeSkipConfirm && !ui.Confirm(fmt.Sprintf("Remove account '%s'?", acc.Name)) {
		ui.ShowInfo("Cancelled")
		return
	}

	manager := account.NewManager(cfg)
	if err := manager.Remove(acc.Name); err != nil {
		showFailure(fmt.Sprintf("Failed to remove account: %v", err))
		return
	}

	// Forget stored health results for the account
	kept := cfg.HealthChecks[:0]
	for _, h := range cfg.HealthChecks {
		if !strings.EqualFold(h.AccountName, acc.Name) {
			kept = append(kept, h)
		}
	}
	cfg.HealthChecks = kept

	if err := config.Save(cfg); err != nil {
		showFailure(fmt.Sprintf("Failed to save config: %v", err))
		return
	}

	ui.ShowSuccess(fmt.Sprintf("Account '%s' removed", acc.Name))

	// Don't leave the account's token behind in ~/.git-credentials
	if acc.Token != nil {
		info := GetPlatformInfo(&acc)
		host := git.HostWithoutPort(info.Host)
		if removed, err := git.RemoveCredential(acc.Token.Username, host); err != nil {
			ui.ShowWarning(fmt.Sprintf("Could not remove stored credential for %s: %v", host, err))
		} else if removed {
			ui.ShowInfo(fmt.Sprintf("Removed stored token for %s@%s from ~/.git-credentials", acc.Token.Username, host))
		}
	}
}
