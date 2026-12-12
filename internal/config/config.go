package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/podsni/ghox/internal/platform"
)

// AppDirName is the name of the configuration directory used by ghox.
const AppDirName = "ghox"

// LegacyDirNames lists configuration directories used by earlier names of
// this tool. They are read (and migrated) when no ghox config exists yet.
var LegacyDirNames = []string{"ghe", "github-switch"}

// Manager handles configuration loading and saving
type Manager struct {
	primaryPath string
	legacyPaths []string
}

// NewManager creates a new configuration manager
func NewManager() *Manager {
	legacy := make([]string, 0, len(LegacyDirNames))
	for _, name := range LegacyDirNames {
		legacy = append(legacy, filepath.Join(platform.GetConfigDir(name), "config.json"))
	}
	return NewManagerWithPaths(filepath.Join(platform.GetConfigDir(AppDirName), "config.json"), legacy...)
}

// NewManagerWithPaths creates a manager that uses explicit config file paths.
func NewManagerWithPaths(primaryPath string, legacyPaths ...string) *Manager {
	return &Manager{primaryPath: primaryPath, legacyPaths: legacyPaths}
}

// GetConfigPath returns the primary configuration file path
func (m *Manager) GetConfigPath() string {
	return m.primaryPath
}

// Load reads the configuration from disk
// It tries the primary path first, then falls back to legacy paths
func (m *Manager) Load() (*AppConfig, error) {
	paths := append([]string{m.primaryPath}, m.legacyPaths...)

	for _, path := range paths {
		cfg, err := m.loadFromPath(path)
		if err == nil {
			// If loaded from a legacy path, migrate to the new location
			if path != m.primaryPath {
				_ = m.Save(cfg) // Ignore migration errors
			}
			return cfg, nil
		}

		// If file doesn't exist, try next path
		if os.IsNotExist(err) {
			continue
		}

		// For other errors (e.g. corrupt JSON), report which file is broken
		// and how to get going again; the file is never overwritten
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &syntaxErr) || errors.As(err, &typeErr) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("%s is not a valid ghox config (%v); fix it, or move it aside (e.g. rename it to config.json.bak) to start with an empty configuration", path, err)
		}
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}

	// No config file found, return empty config
	return NewAppConfig(), nil
}

// loadFromPath loads configuration from a specific path
func (m *Manager) loadFromPath(path string) (*AppConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// An empty file (e.g. truncated by an editor) is an empty configuration
	if len(bytes.TrimSpace(data)) == 0 {
		return NewAppConfig(), nil
	}

	var cfg AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	// Ensure slices are not nil
	if cfg.Accounts == nil {
		cfg.Accounts = []Account{}
	}

	return &cfg, nil
}

// Save writes the configuration to disk atomically.
// The file may contain access tokens, so it is only readable by the owner.
func (m *Manager) Save(cfg *AppConfig) error {
	if cfg == nil {
		return fmt.Errorf("cannot save nil config")
	}

	// Ensure directory exists
	dir := filepath.Dir(m.primaryPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	// Marshal with indentation for readability
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	// Add trailing newline
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Chmod(0600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, m.primaryPath); err != nil {
		cleanup()
		return err
	}
	return nil
}

// Global manager instance
var (
	defaultManager     *Manager
	defaultManagerOnce sync.Once
)

// GetManager returns the default configuration manager
func GetManager() *Manager {
	defaultManagerOnce.Do(func() {
		defaultManager = NewManager()
	})
	return defaultManager
}

// Load is a convenience function to load configuration
func Load() (*AppConfig, error) {
	return GetManager().Load()
}

// Save is a convenience function to save configuration
func Save(cfg *AppConfig) error {
	return GetManager().Save(cfg)
}

// ToJSON serializes an Account to JSON string for debugging
func (a *Account) ToJSON() (string, error) {
	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// FromJSON deserializes an Account from JSON string
func AccountFromJSON(jsonStr string) (*Account, error) {
	var acc Account
	if err := json.Unmarshal([]byte(jsonStr), &acc); err != nil {
		return nil, err
	}
	return &acc, nil
}

// ToJSON serializes AppConfig to JSON string for debugging
func (c *AppConfig) ToJSON() (string, error) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// AppConfigFromJSON deserializes AppConfig from JSON string
func AppConfigFromJSON(jsonStr string) (*AppConfig, error) {
	var cfg AppConfig
	if err := json.Unmarshal([]byte(jsonStr), &cfg); err != nil {
		return nil, err
	}

	// Ensure slices are not nil
	if cfg.Accounts == nil {
		cfg.Accounts = []Account{}
	}
	if cfg.ActivityLog == nil {
		cfg.ActivityLog = []ActivityLogEntry{}
	}
	if cfg.HealthChecks == nil {
		cfg.HealthChecks = []HealthStatus{}
	}

	return &cfg, nil
}

// Clone creates a deep copy of an Account
func (a *Account) Clone() Account {
	clone := Account{
		Name:        a.Name,
		GitUserName: a.GitUserName,
		GitEmail:    a.GitEmail,
	}

	if a.SSH != nil {
		clone.SSH = &SshConfig{
			KeyPath:   a.SSH.KeyPath,
			HostAlias: a.SSH.HostAlias,
		}
	}

	if a.Token != nil {
		clone.Token = &TokenConfig{
			Username: a.Token.Username,
			Token:    a.Token.Token,
		}
	}

	if a.Platform != nil {
		clone.Platform = &PlatformConfig{
			Type:   a.Platform.Type,
			Domain: a.Platform.Domain,
			ApiUrl: a.Platform.ApiUrl,
		}
	}

	return clone
}

// Equals checks if two accounts are equal
func (a *Account) Equals(other *Account) bool {
	if a == nil || other == nil {
		return a == other
	}

	if a.Name != other.Name || a.GitUserName != other.GitUserName || a.GitEmail != other.GitEmail {
		return false
	}

	// Compare SSH
	if (a.SSH == nil) != (other.SSH == nil) {
		return false
	}
	if a.SSH != nil {
		if a.SSH.KeyPath != other.SSH.KeyPath || a.SSH.HostAlias != other.SSH.HostAlias {
			return false
		}
	}

	// Compare Token
	if (a.Token == nil) != (other.Token == nil) {
		return false
	}
	if a.Token != nil {
		if a.Token.Username != other.Token.Username || a.Token.Token != other.Token.Token {
			return false
		}
	}

	// Compare Platform
	if (a.Platform == nil) != (other.Platform == nil) {
		return false
	}
	if a.Platform != nil {
		if a.Platform.Type != other.Platform.Type || a.Platform.Domain != other.Platform.Domain || a.Platform.ApiUrl != other.Platform.ApiUrl {
			return false
		}
	}

	return true
}
