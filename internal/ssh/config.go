package ssh

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/podsni/ghox/internal/platform"
)

// GetSSHConfigPath returns the path to SSH config file
func GetSSHConfigPath() string {
	return filepath.Join(platform.GetSSHDir(), "config")
}

// EnsureConfigBlock ensures an SSH Host block exists in the config file
// If the block already exists, it updates it; otherwise, it appends a new block
func EnsureConfigBlock(alias, keyPath, hostname string) error {
	if hostname == "" {
		hostname = "github.com"
	}

	sshDir := platform.GetSSHDir()
	configPath := GetSSHConfigPath()

	// Ensure SSH directory exists with proper permissions
	if err := platform.EnsureDir(sshDir, 0700); err != nil {
		return fmt.Errorf("failed to create SSH directory: %w", err)
	}

	// Read existing config
	var content string
	data, err := os.ReadFile(configPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("failed to read SSH config: %w", err)
		}
		content = ""
	} else {
		content = string(data)
	}

	content = SetHostBlock(content, alias, buildHostBlock(alias, keyPath, hostname))

	// Write config file
	if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
		return fmt.Errorf("failed to write SSH config: %w", err)
	}

	return nil
}

// SetHostBlock returns content with the Host block for alias replaced by block,
// or with block appended when no such Host block exists yet.
func SetHostBlock(content, alias, block string) string {
	lines := strings.Split(content, "\n")
	if start, end, ok := findHostBlock(lines, alias); ok {
		updated := append([]string{}, lines[:start]...)
		updated = append(updated, strings.Split(block, "\n")...)
		updated = append(updated, lines[end:]...)
		return strings.Join(updated, "\n")
	}

	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if content != "" {
		content += "\n"
	}
	return content + block + "\n"
}

// buildHostBlock creates an SSH Host block string
func buildHostBlock(alias, keyPath, hostname string) string {
	return fmt.Sprintf(`Host %s
  HostName %s
  User git
  IdentityFile %s
  IdentitiesOnly yes`, alias, hostname, quoteConfigValue(configPath(keyPath)))
}

// configPath converts a key path for ssh_config. OpenSSH for Windows accepts
// forward slashes, while backslashes can be taken as escape characters inside
// quoted values, so Windows paths are written as C:/Users/... .
func configPath(p string) string {
	return filepath.ToSlash(p)
}

// quoteConfigValue quotes an ssh_config value when it contains whitespace
func quoteConfigValue(v string) string {
	if strings.ContainsAny(v, " \t") && !strings.HasPrefix(v, "\"") {
		return "\"" + v + "\""
	}
	return v
}

var (
	hostLinePattern    = regexp.MustCompile(`(?i)^\s*Host\s+(.+?)\s*$`)
	sectionLinePattern = regexp.MustCompile(`(?i)^\s*(Host|Match)(\s|$)`)
)

// isHostLineFor reports whether line is exactly "Host <alias>"
func isHostLineFor(line, alias string) bool {
	m := hostLinePattern.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	fields := strings.Fields(m[1])
	return len(fields) == 1 && fields[0] == alias
}

// findHostBlock locates the "Host <alias>" block. It returns the index of the
// Host line and the index one past the last line that belongs to the block.
// A block ends at the next Host or Match line; trailing blank lines are not
// part of the block so blocks stay visually separated.
func findHostBlock(lines []string, alias string) (start, end int, ok bool) {
	for i, line := range lines {
		if !isHostLineFor(line, alias) {
			continue
		}
		end = len(lines)
		for j := i + 1; j < len(lines); j++ {
			if sectionLinePattern.MatchString(lines[j]) {
				end = j
				break
			}
		}
		for end > i+1 && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		return i, end, true
	}
	return 0, 0, false
}

// containsHostBlock checks if a Host block exists in the config
func containsHostBlock(content, alias string) bool {
	_, _, ok := findHostBlock(strings.Split(content, "\n"), alias)
	return ok
}

// RemoveHostBlock removes a Host block from the SSH config
func RemoveHostBlock(alias string) error {
	configPath := GetSSHConfigPath()

	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // Nothing to remove
		}
		return fmt.Errorf("failed to read SSH config: %w", err)
	}

	content := string(data)
	if !containsHostBlock(content, alias) {
		return nil // Block doesn't exist
	}

	return os.WriteFile(configPath, []byte(removeHostBlocks(content, alias)), 0600)
}

// removeHostBlocks removes every "Host <alias>" block from content
func removeHostBlocks(content, alias string) string {
	lines := strings.Split(content, "\n")
	for {
		start, end, ok := findHostBlock(lines, alias)
		if !ok {
			break
		}
		// Also drop one blank separator line after the block
		if end < len(lines) && strings.TrimSpace(lines[end]) == "" {
			end++
		}
		lines = append(lines[:start:start], lines[end:]...)
	}

	result := strings.TrimSpace(strings.Join(lines, "\n"))
	if result == "" {
		return ""
	}
	return result + "\n"
}

// GetHostBlock retrieves a Host block from the SSH config
func GetHostBlock(alias string) (string, error) {
	configPath := GetSSHConfigPath()

	data, err := os.ReadFile(configPath)
	if err != nil {
		return "", err
	}

	lines := strings.Split(string(data), "\n")
	start, end, ok := findHostBlock(lines, alias)
	if !ok {
		return "", fmt.Errorf("host block not found: %s", alias)
	}

	return strings.Join(lines[start:end], "\n"), nil
}
