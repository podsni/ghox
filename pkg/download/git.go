package download

import (
	"encoding/json"
	"fmt"
	"golang.org/x/term"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/podsni/ghox/internal/platform"
	"github.com/podsni/ghox/internal/ui"
)

// GitOptions configures git download behavior
type GitOptions struct {
	Branch    string
	Output    string
	OutputDir string
	Depth     int
	Overwrite bool
}

// ReleaseOptions configures release download behavior
type ReleaseOptions struct {
	Version   string
	Asset     string
	OutputDir string
	ListOnly  bool
}

// ParsedGitURL represents a parsed git URL
type ParsedGitURL struct {
	Platform    string // github, gitlab, bitbucket
	Owner       string
	Repo        string
	Branch      string
	FilePath    string
	IsDirectory bool
}

// GitFile downloads a single file from a git repository
func GitFile(url string, opts GitOptions) error {
	parsed, err := parseGitURL(url)
	if err != nil {
		return err
	}

	if opts.Branch != "" {
		parsed.Branch = opts.Branch
	}

	if parsed.IsDirectory {
		return fmt.Errorf("this URL points to a directory, use 'dlx dir' instead")
	}

	if parsed.Branch == "" {
		parsed.Branch = "main"
	}

	rawURL := toRawURL(parsed)
	filename := opts.Output
	if filename == "" {
		filename = filepath.Base(parsed.FilePath)
	}

	ui.ShowSection("Downloading File")
	ui.ShowKeyValue("Repository", fmt.Sprintf("%s/%s", parsed.Owner, parsed.Repo))
	ui.ShowKeyValue("Branch", parsed.Branch)
	ui.ShowKeyValue("File", parsed.FilePath)
	fmt.Println()

	downloadOpts := Options{
		Output:          filename,
		OutputDir:       opts.OutputDir,
		Overwrite:       opts.Overwrite,
		ShowProgress:    true,
		FollowRedirects: true,
	}

	return FromURL(rawURL, downloadOpts)
}

// GitDirectory downloads a directory from a git repository
func GitDirectory(url string, opts GitOptions) error {
	parsed, err := parseGitURL(url)
	if err != nil {
		return err
	}

	if opts.Branch != "" {
		parsed.Branch = opts.Branch
	}

	if parsed.Platform != "github" {
		return fmt.Errorf("directory download only supported for GitHub")
	}

	ui.ShowSection("Downloading Directory")
	ui.ShowKeyValue("Repository", fmt.Sprintf("%s/%s", parsed.Owner, parsed.Repo))
	if parsed.Branch != "" {
		ui.ShowKeyValue("Branch", parsed.Branch)
	} else {
		ui.ShowKeyValue("Branch", "(default)")
	}
	ui.ShowKeyValue("Path", parsed.FilePath)
	fmt.Println()

	// Fetch directory contents
	files, err := fetchDirectoryContents(parsed, opts.Depth)
	if err != nil {
		return err
	}

	if len(files) == 0 {
		ui.ShowWarning("No files found in directory")
		return nil
	}

	ui.ShowInfo(fmt.Sprintf("Found %d files", len(files)))

	// Download all files
	outputDir := opts.OutputDir
	if outputDir == "" {
		outputDir = parsed.Repo
	}

	successful := 0
	for _, file := range files {
		relPath := file.Path
		if parsed.FilePath != "" {
			relPath = strings.TrimPrefix(file.Path, parsed.FilePath+"/")
		}

		outputPath := filepath.Join(outputDir, relPath)
		dir := filepath.Dir(outputPath)
		if err := platform.EnsureDir(dir, 0755); err != nil {
			ui.ShowError(fmt.Sprintf("Failed to create directory: %v", err))
			continue
		}

		downloadOpts := Options{
			Output:          filepath.Base(outputPath),
			OutputDir:       dir,
			Overwrite:       opts.Overwrite,
			ShowProgress:    false,
			FollowRedirects: true,
		}

		if err := FromURL(file.URL, downloadOpts); err != nil {
			ui.ShowError(fmt.Sprintf("Failed to download %s: %v", file.Path, err))
		} else {
			successful++
		}
	}

	ui.ShowSuccess(fmt.Sprintf("Downloaded %d/%d files to %s", successful, len(files), outputDir))
	return nil
}

// GitRelease downloads release assets from GitHub
func GitRelease(url string, opts ReleaseOptions) error {
	parsed, err := parseGitURL(url)
	if err != nil {
		return err
	}

	if parsed.Platform != "github" {
		return fmt.Errorf("release download only supported for GitHub")
	}

	ui.ShowSection("GitHub Release")
	ui.ShowKeyValue("Repository", fmt.Sprintf("%s/%s", parsed.Owner, parsed.Repo))

	// Fetch release info
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", parsed.Owner, parsed.Repo)
	if opts.Version != "" {
		apiURL = fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/tags/%s", parsed.Owner, parsed.Repo, neturl.PathEscape(opts.Version))
	}

	resp, err := apiGet(apiURL)
	if err != nil {
		return fmt.Errorf("failed to fetch release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("release not found: %s", resp.Status)
	}

	var release struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return fmt.Errorf("failed to parse release: %w", err)
	}

	ui.ShowKeyValue("Version", release.TagName)
	if len(release.PublishedAt) >= 10 {
		ui.ShowKeyValue("Published", release.PublishedAt[:10])
	}
	fmt.Println()

	if len(release.Assets) == 0 {
		ui.ShowWarning("No assets found in this release")
		return nil
	}

	// Filter assets
	assets := release.Assets
	if opts.Asset != "" {
		var filtered []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
		}
		for _, a := range assets {
			if strings.Contains(strings.ToLower(a.Name), strings.ToLower(opts.Asset)) {
				filtered = append(filtered, a)
			}
		}
		assets = filtered
	}

	if len(assets) == 0 {
		ui.ShowWarning(fmt.Sprintf("No assets found matching: %s", opts.Asset))
		return nil
	}

	// List assets
	fmt.Println(ui.Primary("Available assets:"))
	for i, asset := range assets {
		size := formatSize(asset.Size)
		fmt.Printf("  %s %s (%s)\n", ui.Dim(fmt.Sprintf("[%d]", i+1)), asset.Name, size)
	}
	fmt.Println()

	if opts.ListOnly {
		return nil
	}

	var toDownload []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	}

	// An --asset filter already says what to fetch; otherwise ask
	choice := "all"
	if opts.Asset == "" {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return fmt.Errorf("choose assets with --asset <filter> (or --list to only list them); no terminal to ask")
		}
		choice = strings.TrimSpace(ui.Prompt("Select asset to download (number or 'all')"))
		if choice == "" {
			ui.ShowInfo("Nothing selected")
			return nil
		}
	}

	if strings.EqualFold(choice, "all") {
		toDownload = assets
	} else {
		var idx int
		_, _ = fmt.Sscanf(choice, "%d", &idx)
		if idx < 1 || idx > len(assets) {
			return fmt.Errorf("invalid selection")
		}
		toDownload = append(toDownload, assets[idx-1])
	}

	// Download selected assets
	failed := 0
	for _, asset := range toDownload {
		downloadOpts := Options{
			Output:          sanitizeFilename(asset.Name),
			OutputDir:       opts.OutputDir,
			ShowProgress:    true,
			FollowRedirects: true,
		}

		if err := FromURL(asset.BrowserDownloadURL, downloadOpts); err != nil {
			ui.ShowError(fmt.Sprintf("Failed to download %s: %v", asset.Name, err))
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d asset downloads failed", failed, len(toDownload))
	}

	return nil
}

var (
	githubBlobPattern = regexp.MustCompile(`github\.com/([^/]+)/([^/]+)/blob/([^/]+)/(.+)`)
	githubRawPattern  = regexp.MustCompile(`^https?://raw\.githubusercontent\.com/([^/]+)/([^/]+)/([^/]+)/(.+)$`)
	githubTreePattern = regexp.MustCompile(`github\.com/([^/]+)/([^/]+)/tree/([^/]+)(?:/(.*))?`)
	githubRepoPattern = regexp.MustCompile(`github\.com/([^/]+)/([^/]+)`)
	gitlabBlobPattern = regexp.MustCompile(`gitlab\.com/([^/]+)/([^/]+)/-/blob/([^/]+)/(.+)`)
	gitlabTreePattern = regexp.MustCompile(`gitlab\.com/([^/]+)/([^/]+)/-/tree/([^/]+)(?:/(.*))?`)
)

// parseGitURL parses a git repository URL
func parseGitURL(rawURL string) (*ParsedGitURL, error) {
	parsed := &ParsedGitURL{}

	// Ignore query string and fragment (for example "#L10" on blob URLs)
	url := rawURL
	if idx := strings.IndexAny(url, "?#"); idx >= 0 {
		url = url[:idx]
	}
	url = strings.TrimRight(url, "/")

	// GitHub patterns
	if matches := githubBlobPattern.FindStringSubmatch(url); matches != nil {
		parsed.Platform = "github"
		parsed.Owner = matches[1]
		parsed.Repo = matches[2]
		parsed.Branch = matches[3]
		parsed.FilePath = matches[4]
		parsed.IsDirectory = false
		return parsed, nil
	}

	if matches := githubRawPattern.FindStringSubmatch(url); matches != nil {
		parsed.Platform = "github"
		parsed.Owner = matches[1]
		parsed.Repo = matches[2]
		parsed.Branch = matches[3]
		parsed.FilePath = matches[4]
		parsed.IsDirectory = false
		return parsed, nil
	}

	if matches := githubTreePattern.FindStringSubmatch(url); matches != nil {
		parsed.Platform = "github"
		parsed.Owner = matches[1]
		parsed.Repo = matches[2]
		parsed.Branch = matches[3]
		parsed.FilePath = strings.Trim(matches[4], "/")
		parsed.IsDirectory = true
		return parsed, nil
	}

	if matches := githubRepoPattern.FindStringSubmatch(url); matches != nil {
		parsed.Platform = "github"
		parsed.Owner = matches[1]
		parsed.Repo = strings.TrimSuffix(matches[2], ".git")
		parsed.IsDirectory = true // Branch stays empty: the repository's default branch
		return parsed, nil
	}

	// GitLab patterns
	if matches := gitlabBlobPattern.FindStringSubmatch(url); matches != nil {
		parsed.Platform = "gitlab"
		parsed.Owner = matches[1]
		parsed.Repo = matches[2]
		parsed.Branch = matches[3]
		parsed.FilePath = matches[4]
		parsed.IsDirectory = false
		return parsed, nil
	}

	if matches := gitlabTreePattern.FindStringSubmatch(url); matches != nil {
		parsed.Platform = "gitlab"
		parsed.Owner = matches[1]
		parsed.Repo = matches[2]
		parsed.Branch = matches[3]
		parsed.FilePath = strings.Trim(matches[4], "/")
		parsed.IsDirectory = true
		return parsed, nil
	}

	return nil, fmt.Errorf("unsupported URL format: %s (expected https://github.com/<owner>/<repo>[/blob|tree/<ref>/<path>], https://raw.githubusercontent.com/<owner>/<repo>/<ref>/<path> or https://gitlab.com/<group>/<project>/-/blob|tree/<ref>/<path>)", rawURL)
}

// toRawURL converts a parsed URL to raw download URL
func toRawURL(parsed *ParsedGitURL) string {
	switch parsed.Platform {
	case "github":
		return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s",
			parsed.Owner, parsed.Repo, parsed.Branch, parsed.FilePath)
	case "gitlab":
		return fmt.Sprintf("https://gitlab.com/%s/%s/-/raw/%s/%s",
			parsed.Owner, parsed.Repo, parsed.Branch, parsed.FilePath)
	default:
		return ""
	}
}

type fileInfo struct {
	Path string
	URL  string
}

// apiClient is used for GitHub API calls (the default client has no timeout)
var apiClient = &http.Client{Timeout: 30 * time.Second}

func apiGet(apiURL string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ghox")
	req.Header.Set("Accept", "application/vnd.github+json")
	return apiClient.Do(req)
}

// contentsAPIURL builds the GitHub "contents" API URL for a path inside a repository
func contentsAPIURL(parsed *ParsedGitURL, path string) string {
	segments := strings.Split(path, "/")
	for i, seg := range segments {
		segments[i] = neturl.PathEscape(seg)
	}
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/contents/%s",
		neturl.PathEscape(parsed.Owner), neturl.PathEscape(parsed.Repo), strings.Join(segments, "/"))
	if parsed.Branch != "" {
		apiURL += "?ref=" + neturl.QueryEscape(parsed.Branch)
	}
	return apiURL
}

// fetchDirectoryContents fetches all files in a directory
func fetchDirectoryContents(parsed *ParsedGitURL, maxDepth int) ([]fileInfo, error) {
	var files []fileInfo

	var fetchRecursive func(path string, depth int) error
	fetchRecursive = func(path string, depth int) error {
		if depth > maxDepth {
			return nil
		}

		resp, err := apiGet(contentsAPIURL(parsed, path))
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("API error: %s", resp.Status)
		}

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}

		var contents []struct {
			Name        string `json:"name"`
			Path        string `json:"path"`
			Type        string `json:"type"`
			DownloadURL string `json:"download_url"`
		}

		if err := json.Unmarshal(body, &contents); err != nil {
			return fmt.Errorf("%q is not a directory: %w", path, err)
		}

		for _, item := range contents {
			if item.Type == "file" {
				files = append(files, fileInfo{
					Path: item.Path,
					URL:  item.DownloadURL,
				})
			} else if item.Type == "dir" {
				if err := fetchRecursive(item.Path, depth+1); err != nil {
					ui.ShowWarning(fmt.Sprintf("Skipping %s: %v", item.Path, err))
				}
			}
		}

		return nil
	}

	if err := fetchRecursive(parsed.FilePath, 0); err != nil {
		return nil, err
	}

	return files, nil
}

func formatSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	if bytes < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	}
	if bytes < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	}
	return fmt.Sprintf("%.1f GB", float64(bytes)/(1024*1024*1024))
}
