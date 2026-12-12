package commands

import (
	"fmt"
	"time"

	"github.com/podsni/ghox/internal/account"
	"github.com/podsni/ghox/internal/config"
	"github.com/podsni/ghox/internal/git"
	"github.com/podsni/ghox/internal/ssh"
	"github.com/podsni/ghox/internal/ui"
	"github.com/spf13/cobra"
)

// NewHealthCmd creates the health command
func NewHealthCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "health",
		Short: "Check health of all accounts",
		Run: func(cmd *cobra.Command, args []string) {
			runHealthCheck()
		},
	}
}

// NewLogCmd creates the log command
func NewLogCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "log",
		Short: "Show activity log",
		Run: func(cmd *cobra.Command, args []string) {
			runActivityLog()
		},
	}
}

func runHealthCheck() {
	cfg, err := config.Load()
	if err != nil {
		showFailure(fmt.Sprintf("Failed to load config: %v", err))
		return
	}

	if len(cfg.Accounts) == 0 {
		ui.ShowWarning("No accounts configured")
		return
	}

	ui.ShowSection("Health Check")

	// Fix permissions for ALL SSH keys first
	fixedCount, _ := ssh.FixAllKeyPermissions()
	if fixedCount > 0 {
		ui.ShowSuccess(fmt.Sprintf("✓ Fixed permissions for %d SSH key(s)", fixedCount))
	}

	// Track summary
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	var statuses []config.HealthStatus
	total := len(cfg.Accounts)
	healthy := 0
	warnings := 0
	errors := 0

	for _, acc := range cfg.Accounts {
		// Get platform info using helper
		platform := GetPlatformInfo(&acc)

		fmt.Printf("\n%s %s %s (%s)\n", ui.Primary("Checking:"), acc.Name, platform.Icon, platform.Name)

		passed, failed := 0, 0
		status := config.HealthStatus{AccountName: acc.Name, LastChecked: checkedAt}

		if acc.SSH != nil {
			expandedPath := ExpandKeyPath(acc.SSH.KeyPath)

			spinner := ui.NewSpinner(fmt.Sprintf("  Testing SSH with %s...", acc.SSH.KeyPath))
			spinner.Start()

			ok, msg, _ := ssh.TestConnectionWithKey(platform.Host, expandedPath)
			status.SshValid = &ok
			if !ok {
				status.SshError = msg
			}
			if ok {
				passed++
				spinner.StopWithSuccess(fmt.Sprintf("  SSH: %s", msg))
			} else {
				spinner.StopWithError(fmt.Sprintf("  SSH: %s", msg))
				exitStatus = 1
				failed++
			}
		}

		if acc.Token != nil {
			spinner := ui.NewSpinner("  Testing Token...")
			spinner.Start()

			domain, apiURL := "", ""
			if acc.Platform != nil {
				domain, apiURL = acc.Platform.Domain, acc.Platform.ApiUrl
			}
			ok, msg, _ := git.TestTokenAuthForPlatform(platform.Type, domain, apiURL, acc.Token.Username, acc.Token.Token)
			status.TokenValid = &ok
			if !ok {
				status.TokenError = msg
			}
			if ok {
				passed++
				spinner.StopWithSuccess(fmt.Sprintf("  Token: %s", msg))
			} else {
				spinner.StopWithError(fmt.Sprintf("  Token: %s", msg))
				exitStatus = 1
				failed++
			}
		}

		statuses = append(statuses, status)

		// Warning: some auth methods work, some don't. Error: none work.
		switch {
		case failed == 0 && passed > 0:
			healthy++
		case failed > 0 && passed > 0:
			warnings++
		default:
			if passed == 0 && failed == 0 {
				fmt.Println(ui.Muted("  No SSH key or token configured"))
			}
			errors++
		}
	}

	// Remember the results so that "list" can show health indicators
	cfg.HealthChecks = statuses
	cfg.LastHealthCheck = checkedAt
	if err := config.Save(cfg); err != nil {
		ui.ShowWarning(fmt.Sprintf("Could not save health results: %v", err))
	}
	if errors > 0 {
		exitStatus = 1
	}

	// Show summary
	fmt.Println()
	ui.ShowSeparator()
	fmt.Println()
	fmt.Printf("%s Total: %d | %s Healthy: %d | %s Warnings: %d | %s Errors: %d\n",
		ui.Primary("📊"),
		total,
		ui.Success("✓"),
		healthy,
		ui.Warning("⚠"),
		warnings,
		ui.Error("✗"),
		errors,
	)
}

func runActivityLog() {
	cfg, err := config.Load()
	if err != nil {
		showFailure(fmt.Sprintf("Failed to load config: %v", err))
		return
	}

	if len(cfg.ActivityLog) == 0 {
		ui.ShowInfo("No activity logged yet")
		return
	}

	ui.ShowSection("Activity Log")

	manager := account.NewManager(cfg)
	entries := manager.GetRecentActivity(20)

	for _, entry := range entries {
		status := ui.Success("✓")
		if !entry.Success {
			status = ui.Error("✗")
		}

		fmt.Printf("%s %s %s %s",
			status,
			ui.Dim(shortTimestamp(entry.Timestamp)),
			ui.Primary(entry.Action),
			entry.AccountName,
		)

		if entry.RepoPath != "" {
			fmt.Printf(" → %s", ui.Accent(entry.RepoPath))
		}
		if entry.Method != "" {
			fmt.Printf(" (%s)", entry.Method)
		}
		fmt.Println()
	}
}

// shortTimestamp shows an RFC3339 timestamp (stored in UTC) in local time as
// "2006-01-02 15:04:05"; other (hand-edited or corrupt) values are returned
// as they are instead of panicking.
func shortTimestamp(ts string) string {
	if t, err := time.Parse(time.RFC3339, ts); err == nil {
		return t.Local().Format("2006-01-02 15:04:05")
	}
	return ts
}
