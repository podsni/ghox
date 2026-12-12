package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	DefaultRepoOwner  = "podsni"
	DefaultRepoName   = "ghox"
	DefaultBinaryName = "ghox"

	// LegacyRepoName is the repository name before the rename to ghox. Releases
	// published there are used as a fallback while the new repository has none.
	LegacyRepoName = "ghex"

	// LegacyRepoOwner owns the pre-rename repository.
	LegacyRepoOwner = "dwirx"

	// LegacyBinaryName is the name used by releases published before the
	// project was renamed. Archives and assets with this name are still accepted.
	LegacyBinaryName = "ghex"
)

// Updater handles self-update operations
type Updater struct {
	CurrentVersion string
	RepoOwner      string
	RepoName       string
	BinaryName     string
	Client         *GitHubClient
	BinaryManager  *BinaryManager
}

// NewUpdater creates a new Updater instance
func NewUpdater(currentVersion string) (*Updater, error) {
	bm, err := NewBinaryManager()
	if err != nil {
		return nil, err
	}

	return &Updater{
		CurrentVersion: currentVersion,
		RepoOwner:      DefaultRepoOwner,
		RepoName:       DefaultRepoName,
		BinaryName:     DefaultBinaryName,
		Client:         NewGitHubClient(),
		BinaryManager:  bm,
	}, nil
}

// latestRelease fetches the latest release, falling back to the pre-rename
// repository when the configured one has no releases (or does not exist).
func (u *Updater) latestRelease() (*ReleaseInfo, error) {
	release, err := u.Client.GetLatestRelease(u.RepoOwner, u.RepoName)
	if errors.Is(err, ErrNoReleases) && u.RepoName != LegacyRepoName {
		if legacy, legacyErr := u.Client.GetLatestRelease(LegacyRepoOwner, LegacyRepoName); legacyErr == nil {
			return legacy, nil
		}
	}
	return release, err
}

// CheckForUpdate checks if a newer version is available
func (u *Updater) CheckForUpdate() (*ReleaseInfo, bool, error) {
	release, err := u.latestRelease()
	if err != nil {
		return nil, false, err
	}

	currentVer, err := ParseVersion(u.CurrentVersion)
	if err != nil {
		return release, false, fmt.Errorf("failed to parse current version: %w", err)
	}

	latestVer, err := ParseVersion(release.TagName)
	if err != nil {
		return release, false, fmt.Errorf("failed to parse latest version: %w", err)
	}

	hasUpdate := latestVer.IsNewerThan(currentVer)
	return release, hasUpdate, nil
}

// Update downloads and installs the latest version
func (u *Updater) Update(release *ReleaseInfo, progress ProgressCallback) error {
	// Check write permission
	if err := CheckWritePermission(u.BinaryManager.BinaryPath); err != nil {
		return err
	}

	// Select asset for current platform
	asset, err := SelectAsset(release)
	if err != nil {
		return err
	}

	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "ghox-update-*")
	if err != nil {
		return fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// Download asset (asset.Name comes from the network: keep only the base name)
	archivePath := filepath.Join(tmpDir, filepath.Base(asset.Name))
	if err := u.Client.DownloadAsset(asset, archivePath, progress); err != nil {
		return err
	}

	// Verify the checksum whenever the release publishes a checksums file.
	// A checksums file that can't be fetched or has no entry for our asset is
	// an error: silently skipping verification would defeat its purpose.
	checksumContent, err := u.Client.DownloadChecksums(release)
	if err != nil {
		return fmt.Errorf("failed to download checksums: %w", err)
	}
	if checksumContent != "" {
		entries, err := ParseChecksumFile(checksumContent)
		if err != nil {
			return err
		}
		expectedChecksum, found := FindChecksum(entries, asset.Name)
		if !found {
			return fmt.Errorf("%w: no checksum listed for %s", ErrChecksumMismatch, asset.Name)
		}
		if err := VerifyChecksum(archivePath, expectedChecksum); err != nil {
			return err
		}
	}

	// Extract binary from archive
	binaryPath, err := u.extractBinary(archivePath, tmpDir)
	if err != nil {
		return err
	}

	// Backup current binary
	if err := u.BinaryManager.Backup(); err != nil {
		return err
	}

	// Replace binary
	if err := u.BinaryManager.Replace(binaryPath); err != nil {
		// Try to restore from backup
		_ = u.BinaryManager.Restore()
		return err
	}

	return nil
}

// extractBinary extracts the binary from the downloaded archive
func (u *Updater) extractBinary(archivePath, destDir string) (string, error) {
	if strings.HasSuffix(archivePath, ".zip") {
		return u.extractZip(archivePath, destDir)
	}
	return u.extractTarGz(archivePath, destDir)
}

// binaryNames returns the file names that may hold the executable inside an archive
func (u *Updater) binaryNames() []string {
	names := []string{u.BinaryName, LegacyBinaryName}
	if runtime.GOOS == "windows" {
		for i, n := range names {
			names[i] = n + ".exe"
		}
	}
	return names
}

func (u *Updater) isBinaryName(base string) bool {
	for _, n := range u.binaryNames() {
		if base == n {
			return true
		}
	}
	return false
}

// extractTarGz extracts a .tar.gz archive
func (u *Updater) extractTarGz(archivePath, destDir string) (string, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrExtractFailed, err)
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrExtractFailed, err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrExtractFailed, err)
		}

		// Look for the binary file (regular files only, never directories or links)
		if header.Typeflag != tar.TypeReg || !u.isBinaryName(filepath.Base(header.Name)) {
			continue
		}
		return writeExtracted(tr, destDir, u.binaryNames()[0])
	}

	return "", fmt.Errorf("%w: binary not found in archive", ErrExtractFailed)
}

// extractZip extracts a .zip archive
func (u *Updater) extractZip(archivePath, destDir string) (string, error) {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrExtractFailed, err)
	}
	defer r.Close()

	for _, f := range r.File {
		if f.FileInfo().IsDir() || !u.isBinaryName(filepath.Base(f.Name)) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrExtractFailed, err)
		}
		path, err := writeExtracted(rc, destDir, u.binaryNames()[0])
		rc.Close()
		return path, err
	}

	return "", fmt.Errorf("%w: binary not found in archive", ErrExtractFailed)
}

// writeExtracted writes the extracted executable to destDir/name
func writeExtracted(src io.Reader, destDir, name string) (string, error) {
	destPath := filepath.Join(destDir, name)
	out, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0755)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrExtractFailed, err)
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		return "", fmt.Errorf("%w: %v", ErrExtractFailed, err)
	}
	if err := out.Close(); err != nil {
		return "", fmt.Errorf("%w: %v", ErrExtractFailed, err)
	}
	return destPath, nil
}

// Rollback restores the previous version from backup
func (u *Updater) Rollback() error {
	return u.BinaryManager.Restore()
}

// HasBackup checks if a backup exists for rollback
func (u *Updater) HasBackup() bool {
	return u.BinaryManager.HasBackup()
}

// GetChangelog fetches release notes between current version and latest
func (u *Updater) GetChangelog(fromVersion string) ([]ReleaseInfo, error) {
	releases, err := u.Client.GetReleases(u.RepoOwner, u.RepoName, 20)
	if (err != nil || len(releases) == 0) && u.RepoName != LegacyRepoName {
		// Same fallback as latestRelease: the pre-rename repository
		if legacy, legacyErr := u.Client.GetReleases(LegacyRepoOwner, LegacyRepoName, 20); legacyErr == nil && len(legacy) > 0 {
			releases, err = legacy, nil
		}
	}
	if err != nil {
		return nil, err
	}

	fromVer, err := ParseVersion(fromVersion)
	if err != nil {
		return nil, err
	}

	var changelog []ReleaseInfo
	for _, release := range releases {
		releaseVer, err := ParseVersion(release.TagName)
		if err != nil {
			continue
		}

		// Include releases newer than fromVersion
		if releaseVer.IsNewerThan(fromVer) {
			changelog = append(changelog, release)
		}
	}

	return changelog, nil
}

// FormatChangelog formats release notes for terminal display
func FormatChangelog(releases []ReleaseInfo) string {
	if len(releases) == 0 {
		return "No changes found."
	}

	var sb strings.Builder
	for _, release := range releases {
		sb.WriteString(fmt.Sprintf("\n## %s (%s)\n", release.Name, release.TagName))
		sb.WriteString(release.Body)
		sb.WriteString("\n")
	}

	return sb.String()
}
