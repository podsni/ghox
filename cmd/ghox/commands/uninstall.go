package commands

import (
	"fmt"

	"github.com/podsni/ghox/internal/ui"
	"github.com/podsni/ghox/internal/uninstall"
	"github.com/spf13/cobra"
)

// NewUninstallCmd creates the uninstall command
func NewUninstallCmd() *cobra.Command {
	var force bool
	var purge bool
	var keepConfig bool
	var dryRun bool

	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Uninstall GHOX from your system",
		Long:  "Remove GHOX binary and optionally configuration files from your system",
		Run: func(cmd *cobra.Command, args []string) {
			runUninstall(force, purge, keepConfig, dryRun)
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "Skip confirmation prompts")
	cmd.Flags().BoolVarP(&purge, "purge", "p", false, "Remove configuration files as well")
	cmd.Flags().BoolVar(&keepConfig, "keep-config", false, "Keep configuration files (default when not using --purge)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show what would be removed without actually removing")

	return cmd
}

func runUninstall(force, purge, keepConfig, dryRun bool) {
	svc := uninstall.NewService()

	// Show banner
	ui.ShowSection("GHOX Uninstaller")
	fmt.Println()

	// Get preview
	preview := svc.GetPreview()

	// Show what will be removed
	fmt.Println("Uninstall plan:")
	fmt.Println()

	if svc.BinaryExists() {
		fmt.Printf("  Binary: %s\n", preview.BinaryPath)
	} else {
		fmt.Printf("  Binary: (not found)\n")
	}

	// Config, legacy config and update backups go only with --purge (or
	// when confirmed interactively)
	configNote := "(asked before removing; --purge removes, --keep-config keeps)"
	switch {
	case purge:
		configNote = "(removed: --purge)"
	case keepConfig || force:
		configNote = "(kept; use --purge to remove)"
	}
	for _, p := range preview.FilesToRemove {
		if p == preview.BinaryPath {
			continue
		}
		fmt.Printf("  Config: %s %s\n", p, ui.Muted(configNote))
	}

	if preview.PathEntry != "" {
		fmt.Printf("  PATH entry: %s\n", preview.PathEntry)
	}

	fmt.Println()

	// Dry run - just show preview and exit
	if dryRun {
		ui.ShowInfo("Dry run mode - no files will be removed")
		return
	}

	// Confirm uninstallation
	if !force {
		if !confirm("Do you want to uninstall GHOX?") {
			ui.ShowInfo("Uninstallation cancelled")
			return
		}
	}

	// Ask about config removal if not specified
	removeConfig := purge
	if !purge && !keepConfig && !force {
		fmt.Println()
		removeConfig = confirm("Do you want to remove configuration files as well?")
	}

	// Execute uninstallation
	opts := uninstall.Options{
		Force:      force,
		Purge:      removeConfig,
		KeepConfig: keepConfig && !removeConfig,
		DryRun:     false,
	}

	result := svc.Execute(opts)

	// Show results
	fmt.Println()

	if result.BinaryRemoved {
		ui.ShowSuccess("Binary removed")
	} else if !svc.BinaryExists() {
		ui.ShowInfo("Binary was not installed")
	} else {
		showFailure("Failed to remove binary")
		fmt.Println()
		fmt.Println(svc.GetManualRemovalInstructions())
	}

	if result.ConfigRemoved {
		ui.ShowSuccess("Configuration files removed")
	} else if opts.Purge && svc.ConfigExists() {
		ui.ShowWarning("Some configuration files could not be removed")
	} else if !opts.Purge {
		ui.ShowInfo("Configuration files preserved")
	}

	if result.PathUpdated {
		ui.ShowSuccess("PATH updated")
	}

	// Show errors if any
	if len(result.Errors) > 0 {
		fmt.Println()
		ui.ShowWarning("Some operations failed:")
		for _, err := range result.Errors {
			fmt.Printf("  - %s\n", err)
		}
	}

	// Final message
	fmt.Println()
	if result.Success || result.BinaryRemoved {
		ui.ShowSuccess("GHOX has been uninstalled!")
		fmt.Println()
		fmt.Println("Thank you for using GHOX! 👋")
	} else {
		showFailure("Uninstallation incomplete")
		fmt.Println()
		fmt.Println(svc.GetManualRemovalInstructions())
	}
}

func confirm(prompt string) bool {
	return ui.Confirm(prompt)
}
