package commands

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/podsni/ghox/internal/ui"
	"github.com/spf13/cobra"
)

// Version is set during build
var Version = "0.0.3"

// NewRootCmd creates the root command
func NewRootCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "ghox",
		Short: "Beautiful GitHub Account Switcher & Universal Downloader",
		Long:  "GHOX - Interactive CLI tool for managing multiple GitHub accounts per repository with universal download capabilities",
		Run: func(cmd *cobra.Command, args []string) {
			runInteractive()
		},
	}

	rootCmd.SilenceErrors = true // Execute reports errors itself
	rootCmd.Version = Version
	rootCmd.SetVersionTemplate("ghox v{{.Version}}\n")

	// Add all subcommands
	rootCmd.AddCommand(NewVersionCmd())
	rootCmd.AddCommand(NewStatusCmd())
	rootCmd.AddCommand(NewListCmd())
	rootCmd.AddCommand(NewSwitchCmd())
	rootCmd.AddCommand(NewHealthCmd())
	rootCmd.AddCommand(NewLogCmd())
	rootCmd.AddCommand(NewAddCmd())
	rootCmd.AddCommand(NewRemoveCmd())
	rootCmd.AddCommand(NewEditCmd())

	// SSH commands
	rootCmd.AddCommand(NewSSHCmd())
	rootCmd.AddCommand(NewGlobalSSHCmd())
	rootCmd.AddCommand(NewTestCmd())

	// Download commands (dlx)
	rootCmd.AddCommand(NewDlxCmd())

	// Update command
	rootCmd.AddCommand(NewUpdateCmd())

	// Uninstall command
	rootCmd.AddCommand(NewUninstallCmd())

	// Git shortcuts
	AddGitShortcuts(rootCmd)

	return rootCmd
}

// Execute runs the root command
func Execute() {
	// Handle Ctrl+C gracefully
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-c
		fmt.Println()
		ui.ShowSuccess("Thank you for using GHOX! 👋")
		os.Exit(130) // conventional exit status for SIGINT
	}()

	rootCmd := NewRootCmd()

	// Handle URL arguments for clone
	if len(os.Args) > 1 {
		arg := os.Args[1]
		if isGitURL(arg) {
			targetDir := ""
			if len(os.Args) > 2 {
				targetDir = os.Args[2]
			}
			runClone(arg, targetDir)
			os.Exit(exitStatus)
		}
	}

	if err := rootCmd.Execute(); err != nil {
		showFailure(err.Error())
		os.Exit(1)
	}
	os.Exit(exitStatus)
}
