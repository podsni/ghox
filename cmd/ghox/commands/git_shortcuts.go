package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/podsni/ghox/internal/git"
	"github.com/podsni/ghox/internal/shell"
	"github.com/podsni/ghox/internal/ui"
	"github.com/spf13/cobra"
)

// AddGitShortcuts adds all git shortcut commands
func AddGitShortcuts(rootCmd *cobra.Command) {
	// Git status
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gs",
		Short: "git status",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("status")
		},
	})

	// Git branch
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gb",
		Short: "git branch",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("branch")
		},
	})

	// Git branch -a
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gba",
		Short: "git branch -a",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("branch", "-a")
		},
	})

	// Git branch -r
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gbr",
		Short: "git branch -r",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("branch", "-r")
		},
	})

	// Git fetch
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gf",
		Short: "git fetch origin",
		Run: func(cmd *cobra.Command, args []string) {
			ui.ShowInfo("Fetching from origin...")
			if runGit("fetch", "origin") {
				ui.ShowSuccess("Fetch completed")
			}
		},
	})

	// Git pull
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gp",
		Short: "git pull",
		Run: func(cmd *cobra.Command, args []string) {
			ui.ShowInfo("Pulling from remote...")
			if runGit("pull") {
				ui.ShowSuccess("Pull completed")
			}
		},
	})

	// Git pull --rebase
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gpr",
		Short: "git pull --rebase",
		Run: func(cmd *cobra.Command, args []string) {
			ui.ShowInfo("Pulling with rebase...")
			if runGit("pull", "--rebase") {
				ui.ShowSuccess("Pull completed")
			}
		},
	})

	// Git checkout
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gco [branch]",
		Short: "git checkout",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			runGit("checkout", args[0])
		},
	})

	// Git checkout -b
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gcb [branch]",
		Short: "git checkout -b (create new branch)",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			runGit("checkout", "-b", args[0])
		},
	})

	// Git log
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gl",
		Short: "git log --oneline",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("log", "--oneline", "-20")
		},
	})

	// Git diff
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gd",
		Short: "git diff",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("diff")
		},
	})

	// Git diff staged
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gds",
		Short: "git diff --staged",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("diff", "--staged")
		},
	})

	// Shove command (add, commit, push)
	rootCmd.AddCommand(&cobra.Command{
		Use:   "shove [message]",
		Short: "git add, commit, and push",
		Args:  cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			message := strings.Join(args, " ")
			runShove(message, false)
		},
	})

	// Shove no-confirm
	rootCmd.AddCommand(&cobra.Command{
		Use:   "shovenc [message]",
		Short: "git add, commit, and push (no confirm)",
		Args:  cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			message := strings.Join(args, " ")
			runShove(message, true)
		},
	})

	// Set name
	rootCmd.AddCommand(&cobra.Command{
		Use:   "setname [name]",
		Short: "Set global git user.name",
		Args:  cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			name := strings.Join(args, " ")
			if err := git.SetGlobalIdentity(name, ""); err != nil {
				showFailure(fmt.Sprintf("Failed: %v", err))
				return
			}
			ui.ShowSuccess(fmt.Sprintf("Git user.name set to: %s", name))
		},
	})

	// Set email
	rootCmd.AddCommand(&cobra.Command{
		Use:   "setmail [email]",
		Short: "Set global git user.email",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if !strings.Contains(args[0], "@") {
				ui.ShowWarning(fmt.Sprintf("'%s' does not look like an email address", args[0]))
			}
			if err := git.SetGlobalIdentity("", args[0]); err != nil {
				showFailure(fmt.Sprintf("Failed: %v", err))
				return
			}
			ui.ShowSuccess(fmt.Sprintf("Git user.email set to: %s", args[0]))
		},
	})

	// Show config
	rootCmd.AddCommand(&cobra.Command{
		Use:   "showconfig",
		Short: "Show git configuration",
		Run: func(cmd *cobra.Command, args []string) {
			output, err := git.GetConfigList()
			if err != nil {
				showFailure(fmt.Sprintf("Failed: %v", err))
				return
			}
			fmt.Println(output)
		},
	})

	// Git stash
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gst",
		Short: "git stash",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("stash")
		},
	})

	// Git stash pop
	rootCmd.AddCommand(&cobra.Command{
		Use:   "gstp",
		Short: "git stash pop",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("stash", "pop")
		},
	})

	// Git reset
	rootCmd.AddCommand(&cobra.Command{
		Use:   "greset",
		Short: "git reset HEAD",
		Run: func(cmd *cobra.Command, args []string) {
			runGit("reset", "HEAD")
		},
	})
}

// runGit runs a git command attached to the terminal. It returns false (and
// records git's exit status for the process exit code) when git fails.
func runGit(args ...string) bool {
	err := shell.RunInteractive("git", args...)
	if err == nil {
		return true
	}
	code := shell.GetExitCode(err)
	if code <= 0 {
		code = 1 // git could not be started at all
		showFailure(fmt.Sprintf("Failed to run git: %v", err))
	}
	exitStatus = code
	return false
}

func runShove(message string, noConfirm bool) {
	cwd, _ := os.Getwd()

	if !git.IsGitRepo(cwd) {
		showFailure("Not in a git repository")
		return
	}

	if message == "" {
		showFailure("Commit message is required")
		return
	}

	// Git add (the whole work tree, even when run from a subdirectory)
	ui.ShowInfo("Adding files...")
	if _, err := shell.Run("git", "add", "-A"); err != nil {
		showFailure(fmt.Sprintf("Failed to add files: %v", err))
		return
	}
	ui.ShowSuccess("Files added")

	// Git commit (skipped when nothing is staged; unpushed commits still get pushed)
	if _, err := shell.Run("git", "diff", "--cached", "--quiet"); err == nil {
		ui.ShowInfo("Nothing new to commit")
	} else {
		ui.ShowInfo(fmt.Sprintf("Committing: %s", message))
		if out, err := shell.Run("git", "commit", "-m", message); err != nil {
			showFailure(fmt.Sprintf("Failed to commit: %v %s", err, strings.TrimSpace(out)))
			return
		}
		ui.ShowSuccess("Committed successfully")
	}

	// Push; a branch without upstream gets one so the first push works
	pushArgs := []string{"push", "origin"}
	if _, err := shell.Run("git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		pushArgs = []string{"push", "-u", "origin", "HEAD"}
	}
	if noConfirm || ui.Confirm("Push to origin?") {
		ui.ShowInfo("Pushing to origin...")
		if !runGit(pushArgs...) {
			showFailure("Failed to push")
			return
		}
		ui.ShowSuccess("Pushed successfully")
	} else {
		ui.ShowWarning("Push cancelled")
	}
}
