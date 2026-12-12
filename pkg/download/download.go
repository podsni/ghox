package download

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	neturl "net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/podsni/ghox/internal/platform"
	"github.com/podsni/ghox/internal/ui"
)

// Options configures download behavior
type Options struct {
	Output          string
	OutputDir       string
	Overwrite       bool
	ShowProgress    bool
	ShowInfo        bool
	FollowRedirects bool
	UserAgent       string
	Headers         map[string]string
	Timeout         time.Duration
}

// DefaultOptions returns default download options
func DefaultOptions() Options {
	return Options{
		FollowRedirects: true,
		UserAgent:       "ghox",
		Timeout:         30 * time.Second,
	}
}

// defaultHeaderTimeout is how long to wait for the server to start responding
const defaultHeaderTimeout = 30 * time.Second

// FromURL downloads a file from a URL.
// opts.Timeout bounds the connection and the wait for response headers; the
// body transfer itself is never cut off while data keeps flowing, so large
// files can be downloaded on slow links.
func FromURL(url string, opts Options) error {
	headerTimeout := opts.Timeout
	if headerTimeout <= 0 {
		headerTimeout = defaultHeaderTimeout
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = headerTimeout
	client := &http.Client{Transport: transport}

	if !opts.FollowRedirects {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	// Create request
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	if opts.UserAgent != "" {
		req.Header.Set("User-Agent", opts.UserAgent)
	}
	for k, v := range opts.Headers {
		req.Header.Set(k, v)
	}

	// Show info if requested
	if opts.ShowInfo {
		ui.ShowInfo(fmt.Sprintf("URL: %s", url))
	}

	// Execute request
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}

	// Determine output filename
	filename := opts.Output
	if filename == "" {
		filename = getFilenameFromURL(url)
		if filename == "" {
			filename = getFilenameFromHeader(resp.Header.Get("Content-Disposition"))
		}
		if filename == "" {
			filename = "download"
		}
	}

	// Determine output path
	outputPath := filename
	if opts.OutputDir != "" {
		if err := platform.EnsureDir(opts.OutputDir, 0755); err != nil {
			return fmt.Errorf("failed to create output directory: %w", err)
		}
		outputPath = filepath.Join(opts.OutputDir, filename)
	}

	// Check if file exists
	if !opts.Overwrite && platform.FileExists(outputPath) {
		return fmt.Errorf("file already exists: %s (use --overwrite to replace)", outputPath)
	}

	// Download into a temporary file next to the target and move it into
	// place when complete, so a failed download never leaves a partial file
	// (or destroys an existing one).
	out, err := os.CreateTemp(filepath.Dir(outputPath), ".ghox-download-*")
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	tmpName := out.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	// Download with progress
	var reader io.Reader = resp.Body
	if opts.ShowProgress && resp.ContentLength > 0 {
		reader = &progressReader{
			reader: resp.Body,
			total:  resp.ContentLength,
		}
	}

	written, err := io.Copy(out, reader)
	if err != nil {
		out.Close()
		cleanup()
		return fmt.Errorf("failed to write file: %w", err)
	}
	if err := out.Close(); err != nil {
		cleanup()
		return fmt.Errorf("failed to write file: %w", err)
	}
	if err := os.Chmod(tmpName, 0644); err != nil && !platform.IsWindows() {
		cleanup()
		return fmt.Errorf("failed to set file permissions: %w", err)
	}
	if err := os.Rename(tmpName, outputPath); err != nil {
		cleanup()
		return fmt.Errorf("failed to save file: %w", err)
	}

	if opts.ShowProgress {
		fmt.Println() // New line after progress
	}

	ui.ShowSuccess(fmt.Sprintf("Downloaded: %s (%d bytes)", outputPath, written))
	return nil
}

// sanitizeFilename reduces a name taken from a URL or a server header to a
// plain file name: no directories, so a hostile server can't write outside
// the target directory with names like "../../.bashrc".
func sanitizeFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	if name == "." || name == ".." || name == "/" {
		return ""
	}
	return name
}

// getFilenameFromURL extracts filename from URL
func getFilenameFromURL(rawURL string) string {
	u, err := neturl.Parse(rawURL)
	if err != nil {
		return ""
	}
	if u.Path == "" || strings.HasSuffix(u.Path, "/") {
		return ""
	}
	return sanitizeFilename(u.Path)
}

// getFilenameFromHeader extracts filename from Content-Disposition header
func getFilenameFromHeader(header string) string {
	if header == "" {
		return ""
	}
	// Parse Content-Disposition: attachment; filename="example.pdf"
	_, params, err := mime.ParseMediaType(header)
	if err != nil {
		return ""
	}
	return sanitizeFilename(params["filename"])
}

// progressReader wraps a reader to show download progress
type progressReader struct {
	reader  io.Reader
	total   int64
	current int64
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.reader.Read(p)
	pr.current += int64(n)

	// Print progress
	percent := float64(pr.current) / float64(pr.total) * 100
	fmt.Printf("\rDownloading: %.1f%% (%d/%d bytes)", percent, pr.current, pr.total)

	return n, err
}

// Multiple downloads multiple files from URLs
func Multiple(urls []string, opts Options) error {
	failed := 0
	for _, url := range urls {
		if err := FromURL(url, opts); err != nil {
			ui.ShowError(fmt.Sprintf("Failed to download %s: %v", url, err))
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d downloads failed", failed, len(urls))
	}
	return nil
}
