package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/podsni/ghox/internal/ui"
	"github.com/podsni/ghox/pkg/download"
	"github.com/spf13/cobra"
)

// NewDlxCmd creates the dlx (download) command group
func NewDlxCmd() *cobra.Command {
	dlxCmd := &cobra.Command{
		Use:   "dlx [url]",
		Short: "Universal file downloader",
		Long:  "Download files from any URL (HTTP/HTTPS) or Git repositories",
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if len(args) > 0 {
				output, _ := cmd.Flags().GetString("output")
				outputDir, _ := cmd.Flags().GetString("dir")
				overwrite, _ := cmd.Flags().GetBool("overwrite")
				showInfo, _ := cmd.Flags().GetBool("info")

				opts := download.Options{
					Output:          output,
					OutputDir:       outputDir,
					Overwrite:       overwrite,
					ShowProgress:    true,
					ShowInfo:        showInfo,
					FollowRedirects: true,
				}
				if err := download.FromURL(args[0], opts); err != nil {
					showFailure(err.Error())
				}
			} else {
				runDlxMenu()
			}
		},
	}

	// Flags
	dlxCmd.Flags().StringP("output", "o", "", "Output filename")
	dlxCmd.Flags().StringP("dir", "d", "", "Output directory")
	dlxCmd.Flags().BoolP("overwrite", "w", false, "Overwrite existing files")
	dlxCmd.Flags().BoolP("info", "i", false, "Show file info before download")

	// Subcommands
	dlxCmd.AddCommand(newDlxFileCmd())
	dlxCmd.AddCommand(newDlxDirCmd())
	dlxCmd.AddCommand(newDlxReleaseCmd())
	dlxCmd.AddCommand(newDlxListCmd())

	return dlxCmd
}

func newDlxFileCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "file [url]",
		Short: "Download a single file from Git repository",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			branch, _ := cmd.Flags().GetString("branch")
			output, _ := cmd.Flags().GetString("output")
			outputDir, _ := cmd.Flags().GetString("dir")

			opts := download.GitOptions{
				Branch:    branch,
				Output:    output,
				OutputDir: outputDir,
			}
			if err := download.GitFile(args[0], opts); err != nil {
				showFailure(err.Error())
			}
		},
	}

	cmd.Flags().StringP("branch", "b", "", "Branch/tag/commit")
	cmd.Flags().StringP("output", "o", "", "Output filename")
	cmd.Flags().StringP("dir", "d", "", "Output directory")

	return cmd
}

func newDlxDirCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dir [url]",
		Short: "Download a directory from Git repository",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			branch, _ := cmd.Flags().GetString("branch")
			outputDir, _ := cmd.Flags().GetString("dir")
			depth, _ := cmd.Flags().GetInt("depth")

			opts := download.GitOptions{
				Branch:    branch,
				OutputDir: outputDir,
				Depth:     depth,
			}
			if err := download.GitDirectory(args[0], opts); err != nil {
				showFailure(err.Error())
			}
		},
	}

	cmd.Flags().StringP("branch", "b", "", "Branch/tag/commit")
	cmd.Flags().StringP("dir", "d", "", "Output directory")
	cmd.Flags().IntP("depth", "n", 10, "Max directory depth")

	return cmd
}

func newDlxReleaseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release [repo-url]",
		Short: "Download release assets from GitHub",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			version, _ := cmd.Flags().GetString("version")
			asset, _ := cmd.Flags().GetString("asset")
			outputDir, _ := cmd.Flags().GetString("dir")
			listOnly, _ := cmd.Flags().GetBool("list")

			opts := download.ReleaseOptions{
				Version:   version,
				Asset:     asset,
				OutputDir: outputDir,
				ListOnly:  listOnly,
			}
			if err := download.GitRelease(args[0], opts); err != nil {
				showFailure(err.Error())
			}
		},
	}

	cmd.Flags().StringP("version", "v", "", "Release version/tag (default: latest)")
	cmd.Flags().StringP("asset", "a", "", "Download every asset whose name contains this text (no prompt)")
	cmd.Flags().StringP("dir", "d", "", "Output directory")
	cmd.Flags().BoolP("list", "l", false, "List assets only")

	return cmd
}

func newDlxListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "list [file]",
		Short:   "Download files from a URL list file",
		Long:    "Download every URL in a text file (one per line; empty lines and lines starting with # are skipped).",
		Example: "  ghox dlx list urls.txt -d downloads",
		Args:    cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			outputDir, _ := cmd.Flags().GetString("dir")
			overwrite, _ := cmd.Flags().GetBool("overwrite")
			if err := downloadFromFileList(args[0], outputDir, overwrite); err != nil {
				showFailure(err.Error())
			}
		},
	}
	cmd.Flags().StringP("dir", "d", "", "Output directory")
	cmd.Flags().BoolP("overwrite", "w", false, "Overwrite existing files")
	return cmd
}

func downloadFromFileList(filePath, outputDir string, overwrite bool) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read file list: %w", err)
	}

	lines := strings.Split(string(data), "\n")
	var urls []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			urls = append(urls, line)
		}
	}

	if len(urls) == 0 {
		return fmt.Errorf("no URLs found in file list")
	}

	opts := download.DefaultOptions()
	opts.ShowProgress = true
	opts.OutputDir = outputDir
	opts.Overwrite = overwrite
	return download.Multiple(urls, opts)
}

func runDlxMenu() {
	ui.ShowSection("Download (dlx)")

	options := []string{
		"📥 Download from URL",
		"📄 Download file from Git repo",
		"📁 Download directory from Git repo",
		"🏷️  Download release assets",
		"📋 Download from URL list",
		"🔙 Back to main menu",
	}

	fmt.Println(ui.Primary("Choose an action:"))
	for i, opt := range options {
		fmt.Printf("  %s %s\n", ui.Dim(fmt.Sprintf("[%d]", i+1)), opt)
	}
	fmt.Println()

	choice := ui.Prompt("Enter choice (1-6)")

	switch choice {
	case "1":
		runDownloadURL()
	case "2":
		runDownloadGitFile()
	case "3":
		runDownloadGitDir()
	case "4":
		runDownloadRelease()
	case "5":
		runDownloadFromList()
	case "6":
		return
	default:
		ui.ShowWarning("Invalid choice")
	}
}

func runDownloadURL() {
	url := ui.Prompt("Enter URL to download")
	if url == "" {
		showFailure("URL is required")
		return
	}

	output := ui.Prompt("Output filename (optional, press Enter for auto)")
	outputDir := ui.Prompt("Output directory (optional, press Enter for current)")

	opts := download.Options{
		Output:          output,
		OutputDir:       outputDir,
		ShowProgress:    true,
		FollowRedirects: true,
	}

	if err := download.FromURL(url, opts); err != nil {
		showFailure(err.Error())
	}
}

func runDownloadGitFile() {
	url := ui.Prompt("Enter Git file URL (e.g., https://github.com/user/repo/blob/main/file.txt)")
	if url == "" {
		showFailure("URL is required")
		return
	}

	branch := ui.Prompt("Branch/tag/commit (optional, press Enter for default)")
	output := ui.Prompt("Output filename (optional)")

	opts := download.GitOptions{
		Branch: branch,
		Output: output,
	}

	if err := download.GitFile(url, opts); err != nil {
		showFailure(err.Error())
	}
}

func runDownloadGitDir() {
	url := ui.Prompt("Enter Git directory URL (e.g., https://github.com/user/repo/tree/main/src)")
	if url == "" {
		showFailure("URL is required")
		return
	}

	branch := ui.Prompt("Branch/tag/commit (optional)")
	outputDir := ui.Prompt("Output directory (optional)")

	opts := download.GitOptions{
		Branch:    branch,
		OutputDir: outputDir,
		Depth:     10,
	}

	if err := download.GitDirectory(url, opts); err != nil {
		showFailure(err.Error())
	}
}

func runDownloadRelease() {
	url := ui.Prompt("Enter GitHub repo URL (e.g., https://github.com/user/repo)")
	if url == "" {
		showFailure("URL is required")
		return
	}

	version := ui.Prompt("Version/tag (optional, press Enter for latest)")
	asset := ui.Prompt("Asset name filter (optional)")
	outputDir := ui.Prompt("Output directory (optional)")

	opts := download.ReleaseOptions{
		Version:   version,
		Asset:     asset,
		OutputDir: outputDir,
	}

	if err := download.GitRelease(url, opts); err != nil {
		showFailure(err.Error())
	}
}

func runDownloadFromList() {
	filePath := ui.Prompt("Enter path to URL list file")
	if filePath == "" {
		showFailure("File path is required")
		return
	}

	outputDir := ui.Prompt("Output directory (optional, press Enter for current)")
	if err := downloadFromFileList(filePath, outputDir, false); err != nil {
		showFailure(err.Error())
	}
}
