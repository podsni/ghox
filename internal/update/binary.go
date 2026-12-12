package update

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// BinaryManager handles binary file operations
type BinaryManager struct {
	BinaryPath string
	BackupPath string
}

// NewBinaryManager creates a new BinaryManager
func NewBinaryManager() (*BinaryManager, error) {
	binaryPath, err := GetCurrentBinaryPath()
	if err != nil {
		return nil, err
	}

	backupPath := getBackupPath()

	return &BinaryManager{
		BinaryPath: binaryPath,
		BackupPath: backupPath,
	}, nil
}

// GetCurrentBinaryPath returns the path to the running binary
func GetCurrentBinaryPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to get executable path: %w", err)
	}

	// Resolve symlinks
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("failed to resolve symlinks: %w", err)
	}

	return exe, nil
}

// getBackupPath returns the backup file path based on platform
func getBackupPath() string {
	if runtime.GOOS == "windows" {
		baseDir := os.Getenv("APPDATA")
		if baseDir == "" {
			baseDir = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
		}
		return filepath.Join(baseDir, "ghox", "backup", "ghox.exe.backup")
	}

	// Unix-like systems
	homeDir, err := os.UserHomeDir()
	if err != nil || homeDir == "" {
		// Never fall back to a path relative to the current directory
		homeDir = os.TempDir()
	}
	return filepath.Join(homeDir, ".ghox", "backup", "ghox.backup")
}

// Backup creates a backup of the current binary
func (m *BinaryManager) Backup() error {
	// Ensure backup directory exists
	backupDir := filepath.Dir(m.BackupPath)
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return fmt.Errorf("%w: %v", ErrBackupFailed, err)
	}

	// Copy current binary to backup location
	if err := copyFile(m.BinaryPath, m.BackupPath); err != nil {
		return fmt.Errorf("%w: %v", ErrBackupFailed, err)
	}

	return nil
}

// Restore restores the binary from backup
func (m *BinaryManager) Restore() error {
	if !m.HasBackup() {
		return ErrNoBackupAvailable
	}

	// Copy backup to binary location
	if err := copyFile(m.BackupPath, m.BinaryPath); err != nil {
		return fmt.Errorf("%w: %v", ErrRestoreFailed, err)
	}

	// Set executable permissions on Unix
	if runtime.GOOS != "windows" {
		if err := SetExecutable(m.BinaryPath); err != nil {
			return fmt.Errorf("%w: failed to set permissions: %v", ErrRestoreFailed, err)
		}
	}

	return nil
}

// HasBackup checks if a backup exists
func (m *BinaryManager) HasBackup() bool {
	_, err := os.Stat(m.BackupPath)
	return err == nil
}

// Replace replaces the current binary with a new one
func (m *BinaryManager) Replace(newBinaryPath string) error {
	// On Windows, we need special handling for running executables
	if runtime.GOOS == "windows" {
		return m.replaceWindows(newBinaryPath)
	}

	return m.replaceUnix(newBinaryPath)
}

// replaceUnix handles binary replacement on Unix systems.
// The new binary is copied next to the old one and then renamed over it:
// rename is atomic and works while the old executable is running (no
// "text file busy"), and a failed copy never leaves the install missing.
func (m *BinaryManager) replaceUnix(newBinaryPath string) error {
	tmpPath := m.BinaryPath + ".new"
	_ = os.Remove(tmpPath)

	if err := copyFile(newBinaryPath, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to stage new binary: %w", err)
	}

	if err := SetExecutable(tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to set permissions: %w", err)
	}

	if err := os.Rename(tmpPath, m.BinaryPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to replace binary: %w", err)
	}

	return nil
}

// replaceWindows handles binary replacement on Windows
// Windows doesn't allow replacing a running executable directly
//
// A running .exe cannot be overwritten or deleted, but it can be renamed. The
// new binary is staged next to the old one first (so a failed copy changes
// nothing), the running binary is moved aside to <name>.old and the staged
// file is renamed into place. The .old file is removed by CleanupOldBinary on
// the next start.
func (m *BinaryManager) replaceWindows(newBinaryPath string) error {
	newPath := m.BinaryPath + ".new"
	oldPath := m.BinaryPath + ".old"
	_ = os.Remove(newPath)

	if err := copyFile(newBinaryPath, newPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("failed to stage new binary: %w", err)
	}

	// A leftover .old from an earlier update would make the rename fail
	_ = os.Remove(oldPath)
	if err := os.Rename(m.BinaryPath, oldPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("failed to move current binary aside: %w", err)
	}

	if err := os.Rename(newPath, m.BinaryPath); err != nil {
		_ = os.Rename(oldPath, m.BinaryPath)
		_ = os.Remove(newPath)
		return fmt.Errorf("failed to install new binary: %w", err)
	}

	// Succeeds only when the old binary is no longer running
	_ = os.Remove(oldPath)
	return nil
}

// CleanupOldBinary removes the <exe>.old file a previous Windows self-update
// could not delete while it was running. It is a no-op elsewhere.
func CleanupOldBinary() {
	if runtime.GOOS != "windows" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exe + ".old")
}

// SetExecutable sets executable permissions on Unix systems
func SetExecutable(filePath string) error {
	if runtime.GOOS == "windows" {
		return nil // Windows doesn't need this
	}

	return os.Chmod(filePath, 0755)
}

// copyFile copies a file from src to dst
func copyFile(src, dst string) (err error) {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	// Get source file info for permissions
	srcInfo, err := srcFile.Stat()
	if err != nil {
		return err
	}

	// Create destination file
	dstFile, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, srcInfo.Mode().Perm())
	if err != nil {
		return err
	}
	// Report close errors too: they can be the only sign of a failed write
	defer func() {
		if cerr := dstFile.Close(); err == nil {
			err = cerr
		}
	}()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

// CheckWritePermission checks if we can write to the binary location
func CheckWritePermission(path string) error {
	dir := filepath.Dir(path)

	// Try to create a temp file in the directory
	tmpFile := filepath.Join(dir, ".ghox_permission_check")
	f, err := os.Create(tmpFile)
	if err != nil {
		return fmt.Errorf("%w: cannot write to %s", ErrPermissionDenied, dir)
	}
	f.Close()
	os.Remove(tmpFile)

	return nil
}

// GetBackupInfo returns information about the backup
func (m *BinaryManager) GetBackupInfo() (os.FileInfo, error) {
	if !m.HasBackup() {
		return nil, ErrNoBackupAvailable
	}
	return os.Stat(m.BackupPath)
}
