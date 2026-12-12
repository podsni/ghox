package uninstall

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/podsni/ghox/internal/config"
	"github.com/podsni/ghox/internal/platform"
)

// Options holds uninstall configuration
type Options struct {
	Force      bool // Skip confirmation prompt
	Purge      bool // Remove config files
	KeepConfig bool // Explicitly keep config files
	DryRun     bool // Preview without removing
}

// Preview holds information about what will be removed
type Preview struct {
	BinaryPath    string   `json:"binary_path"`
	ConfigPath    string   `json:"config_path"`
	LegacyConfig  string   `json:"legacy_config,omitempty"`
	PathEntry     string   `json:"path_entry,omitempty"` // Windows only
	FilesToRemove []string `json:"files_to_remove"`
}

// Result holds the result of uninstallation
type Result struct {
	Success       bool     `json:"success"`
	BinaryRemoved bool     `json:"binary_removed"`
	ConfigRemoved bool     `json:"config_removed"`
	PathUpdated   bool     `json:"path_updated"`
	RemovedFiles  []string `json:"removed_files"`
	Errors        []string `json:"errors,omitempty"`
}

// binaryName is the name of the installed executable (without extension)
const binaryName = "ghox"

// Service handles uninstallation operations
type Service struct {
	binaryPath    string
	configPath    string
	legacyConfigs []string
	extraDirs     []string // additional data directories removed together with the config
	installDir    string   // Windows only
}

// NewService creates a new uninstall service
func NewService() *Service {
	s := &Service{
		configPath: platform.GetConfigDir(config.AppDirName),
		extraDirs:  []string{filepath.Join(platform.GetHomeDir(), ".ghox")}, // update backups
	}
	for _, name := range config.LegacyDirNames {
		s.legacyConfigs = append(s.legacyConfigs, platform.GetConfigDir(name))
	}

	// The binary that is running is the one to remove; the default install
	// location only matters when ghox runs from elsewhere (e.g. go run)
	runningExe := runningBinaryPath()

	if platform.IsWindows() {
		// Windows: %LOCALAPPDATA%\ghox\ghox.exe
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(platform.GetHomeDir(), "AppData", "Local")
		}
		s.installDir = filepath.Join(localAppData, binaryName)
		s.binaryPath = filepath.Join(s.installDir, binaryName+".exe")
		s.extraDirs = []string{filepath.Join(platform.GetConfigDir(binaryName), "backup")}
	} else {
		// Linux/macOS: /usr/local/bin/ghox
		s.installDir = "/usr/local/bin"
		s.binaryPath = filepath.Join(s.installDir, binaryName)
	}

	// Installed somewhere else (~/.local/bin, go install, a custom
	// INSTALL_DIR): the running binary wins, so the right copy is removed
	if runningExe != "" {
		s.binaryPath = runningExe
		s.installDir = filepath.Dir(runningExe)
	}

	return s
}

// runningBinaryPath returns the path of the running executable if it is a
// ghox binary, otherwise "".
func runningBinaryPath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	base := strings.TrimSuffix(filepath.Base(exe), ".exe")
	if base != binaryName {
		return ""
	}
	return exe
}

// GetBinaryPath returns the path to the installed binary
func (s *Service) GetBinaryPath() string {
	return s.binaryPath
}

// GetConfigPath returns the path to the config directory
func (s *Service) GetConfigPath() string {
	return s.configPath
}

// GetLegacyConfigPath returns the first existing legacy config directory
// (or the first legacy location when none exists)
func (s *Service) GetLegacyConfigPath() string {
	for _, p := range s.legacyConfigs {
		if platform.FileExists(p) {
			return p
		}
	}
	if len(s.legacyConfigs) > 0 {
		return s.legacyConfigs[0]
	}
	return ""
}

// GetInstallDir returns the install directory (relevant for Windows)
func (s *Service) GetInstallDir() string {
	return s.installDir
}

// GetPreview returns information about what will be removed
func (s *Service) GetPreview() *Preview {
	preview := &Preview{
		BinaryPath:    s.binaryPath,
		ConfigPath:    s.configPath,
		FilesToRemove: []string{},
	}

	// Check binary
	if platform.FileExists(s.binaryPath) {
		preview.FilesToRemove = append(preview.FilesToRemove, s.binaryPath)
	}

	// Check config directories
	if platform.FileExists(s.configPath) {
		preview.FilesToRemove = append(preview.FilesToRemove, s.configPath)
	}

	for _, p := range s.legacyConfigs {
		if platform.FileExists(p) {
			if preview.LegacyConfig == "" {
				preview.LegacyConfig = p
			}
			preview.FilesToRemove = append(preview.FilesToRemove, p)
		}
	}
	for _, p := range s.extraDirs {
		if platform.FileExists(p) {
			preview.FilesToRemove = append(preview.FilesToRemove, p)
		}
	}

	// Windows: check PATH entry
	if platform.IsWindows() {
		currentPath := os.Getenv("PATH")
		if strings.Contains(currentPath, s.installDir) {
			preview.PathEntry = s.installDir
		}
	}

	return preview
}

// Execute performs the uninstallation
func (s *Service) Execute(opts Options) *Result {
	result := &Result{
		Success:      true,
		RemovedFiles: []string{},
		Errors:       []string{},
	}

	// Dry run - just return preview info
	if opts.DryRun {
		preview := s.GetPreview()
		result.RemovedFiles = preview.FilesToRemove
		return result
	}

	// Remove binary
	binaryExisted := platform.FileExists(s.binaryPath)
	if binaryExisted {
		if err := s.RemoveBinary(); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("Failed to remove binary: %v", err))
			result.Success = false
		} else {
			result.BinaryRemoved = true
			result.RemovedFiles = append(result.RemovedFiles, s.binaryPath)
		}
	}

	// Handle config removal
	if opts.Purge || (!opts.KeepConfig && !opts.Force) {
		// Only remove config if --purge is set, or if not --keep-config and not --force
		// When --force is used without --purge, we don't remove config
		if opts.Purge {
			// Collect what exists before removing it
			var existing []string
			for _, p := range s.configDirs() {
				if platform.FileExists(p) {
					existing = append(existing, p)
				}
			}
			if err := s.RemoveConfig(); err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("Failed to remove config: %v", err))
			} else {
				result.ConfigRemoved = true
				result.RemovedFiles = append(result.RemovedFiles, existing...)
			}
		}
	}

	// Windows: remove from PATH
	if platform.IsWindows() {
		if err := s.RemoveFromPath(); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("Failed to update PATH: %v", err))
		}
	}

	return result
}

// RemoveBinary removes the GHOX binary
func (s *Service) RemoveBinary() error {
	if !platform.FileExists(s.binaryPath) {
		return nil // Already removed
	}

	err := removeExecutable(s.binaryPath, s.installDir)
	if err != nil {
		return fmt.Errorf("cannot remove %s: %w (try running with elevated privileges)", s.binaryPath, err)
	}

	// Windows: try to remove install directory if empty
	if platform.IsWindows() && s.installDir != "" {
		entries, err := os.ReadDir(s.installDir)
		if err == nil && len(entries) == 0 {
			os.Remove(s.installDir)
		}
	}

	return nil
}

// configDirs lists every directory RemoveConfig deletes
func (s *Service) configDirs() []string {
	dirs := []string{s.configPath}
	dirs = append(dirs, s.legacyConfigs...)
	dirs = append(dirs, s.extraDirs...)
	return dirs
}

// RemoveConfig removes the config directories (current, legacy and update backups)
func (s *Service) RemoveConfig() error {
	var lastErr error

	for _, dir := range s.configDirs() {
		if platform.FileExists(dir) {
			if err := os.RemoveAll(dir); err != nil {
				lastErr = err
			}
		}
	}

	return lastErr
}

// RemoveFromPath removes the install directory from the Windows user PATH
// (HKCU\Environment), where scripts/install.ps1 adds it. It is a no-op on
// other platforms. Open terminals keep their old PATH until restarted.
func (s *Service) RemoveFromPath() error {
	if runtime.GOOS != "windows" || s.installDir == "" {
		return nil
	}
	if _, err := removeFromUserPath(s.installDir); err != nil {
		return fmt.Errorf("remove %q from your PATH manually: %w", s.installDir, err)
	}
	return nil
}

// removePathEntry returns pathList without entries equal to dir. Windows
// paths compare case-insensitively and with or without a trailing separator.
func removePathEntry(pathList, dir string) (string, bool) {
	normalize := func(p string) string {
		p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), "\""))
		p = strings.TrimRight(p, "\\/")
		return strings.ToLower(p)
	}
	target := normalize(dir)
	var kept []string
	changed := false
	for _, entry := range strings.Split(pathList, ";") {
		if target != "" && normalize(entry) == target {
			changed = true
			continue
		}
		kept = append(kept, entry)
	}
	return strings.Join(kept, ";"), changed
}

// BinaryExists checks if the binary is installed
func (s *Service) BinaryExists() bool {
	return platform.FileExists(s.binaryPath)
}

// ConfigExists checks if config directory exists
func (s *Service) ConfigExists() bool {
	for _, dir := range s.configDirs() {
		if platform.FileExists(dir) {
			return true
		}
	}
	return false
}

// GetManualRemovalInstructions returns instructions for manual removal
func (s *Service) GetManualRemovalInstructions() string {
	if platform.IsWindows() {
		return fmt.Sprintf(`Manual removal instructions:
1. Delete: %s
2. Remove '%s' from your PATH environment variable
3. Optionally delete config: %s`, s.binaryPath, s.installDir, s.configPath)
	}

	return fmt.Sprintf(`Manual removal instructions:
  sudo rm %s
  rm -rf %s`, s.binaryPath, s.configPath)
}
