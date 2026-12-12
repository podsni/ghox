package ssh

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/podsni/ghox/internal/platform"
	"github.com/podsni/ghox/internal/shell"
)

// GenerateKey generates a new Ed25519 SSH key pair
func GenerateKey(keyPath, comment string) error {
	// Expand path
	keyPath = platform.ExpandPath(keyPath)

	// Ensure directory exists
	dir := filepath.Dir(keyPath)
	if err := platform.EnsureDir(dir, 0700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Never overwrite an existing key: ssh-keygen would prompt (invisibly,
	// since its output is captured) and a replaced key can't be recovered.
	if platform.FileExists(keyPath) {
		return fmt.Errorf("SSH key already exists: %s", keyPath)
	}

	// Generate key using ssh-keygen
	args := []string{
		"-t", "ed25519",
		"-f", keyPath,
		"-C", comment,
		"-N", "", // Empty passphrase
	}

	_, err := shell.Run("ssh-keygen", args...)
	if err != nil {
		return fmt.Errorf("failed to generate SSH key: %w", err)
	}

	// Set permissions
	if err := SetKeyPermissions(keyPath); err != nil {
		return fmt.Errorf("failed to set key permissions: %w", err)
	}

	return nil
}

// ImportKey copies an SSH private key to a new location
func ImportKey(srcPath, destPath string) error {
	srcPath = platform.ExpandPath(srcPath)
	destPath = platform.ExpandPath(destPath)

	// Check source exists
	if !platform.FileExists(srcPath) {
		return fmt.Errorf("source key not found: %s", srcPath)
	}

	// Ensure destination directory exists
	dir := filepath.Dir(destPath)
	if err := platform.EnsureDir(dir, 0700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Importing a key onto itself would truncate it
	if sameFile(srcPath, destPath) {
		return fmt.Errorf("source and destination are the same file: %s", srcPath)
	}

	// Copy file
	src, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("failed to open source key: %w", err)
	}
	defer src.Close()

	dst, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("failed to create destination key: %w", err)
	}

	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return fmt.Errorf("failed to copy key: %w", err)
	}
	if err := dst.Close(); err != nil {
		return fmt.Errorf("failed to copy key: %w", err)
	}

	// Set permissions
	return SetKeyPermissions(destPath)
}

// sameFile reports whether a and b refer to the same existing file
func sameFile(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, err := os.Stat(a)
	if err != nil {
		return false
	}
	ib, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ia, ib)
}

// EnsurePublicKey generates a public key from a private key if it doesn't exist
func EnsurePublicKey(privateKeyPath string) (string, error) {
	privateKeyPath = platform.ExpandPath(privateKeyPath)
	pubPath := privateKeyPath + ".pub"

	// Check if public key already exists
	if platform.FileExists(pubPath) {
		return pubPath, nil
	}

	// Generate public key from private key
	output, err := shell.Run("ssh-keygen", "-y", "-f", privateKeyPath)
	if err != nil {
		return "", fmt.Errorf("failed to generate public key: %w", err)
	}

	// Write public key
	pubKey := strings.TrimSpace(output) + "\n"
	if err := os.WriteFile(pubPath, []byte(pubKey), 0644); err != nil {
		return "", fmt.Errorf("failed to write public key: %w", err)
	}

	return pubPath, nil
}

// SetKeyPermissions sets proper permissions on SSH key files
func SetKeyPermissions(keyPath string) error {
	keyPath = platform.ExpandPath(keyPath)

	// Set private key permissions (600)
	if err := os.Chmod(keyPath, 0600); err != nil {
		// On Windows, chmod might not work as expected
		if !platform.IsWindows() {
			return fmt.Errorf("failed to set private key permissions: %w", err)
		}
	}

	if platform.IsWindows() {
		// chmod is meaningless on Windows; OpenSSH checks the ACL instead.
		// Best effort: the key itself is still usable if icacls fails.
		_ = restrictWindowsKeyACL(keyPath)
	}

	// Set public key permissions (644) if exists
	pubPath := keyPath + ".pub"
	if platform.FileExists(pubPath) {
		if err := os.Chmod(pubPath, 0644); err != nil {
			if !platform.IsWindows() {
				return fmt.Errorf("failed to set public key permissions: %w", err)
			}
		}
	}

	return nil
}

// EnsureKeyPermissions checks and fixes SSH key permissions
// Returns true if permissions were fixed, false if already correct
func EnsureKeyPermissions(keyPath string) (bool, error) {
	keyPath = platform.ExpandPath(keyPath)

	// Check if file exists
	info, err := os.Stat(keyPath)
	if err != nil {
		return false, fmt.Errorf("cannot access key: %w", err)
	}

	if platform.IsWindows() {
		// Unix mode bits are synthetic on Windows (always 0666/0444), so
		// they can't tell whether the key is protected; fix the ACL instead.
		return false, restrictWindowsKeyACL(keyPath)
	}

	// Get current permissions
	currentMode := info.Mode().Perm()

	// Check if permissions need fixing (should be 0600 or 0400)
	needsFix := currentMode != 0600 && currentMode != 0400

	if needsFix {
		// Fix permissions
		if err := os.Chmod(keyPath, 0600); err != nil {
			if !platform.IsWindows() {
				return false, fmt.Errorf("failed to fix permissions: %w", err)
			}
		}
		return true, nil
	}

	return false, nil
}

// TestConnection tests SSH connection to a host (uses default SSH key)
func TestConnection(host string) (bool, string, error) {
	return TestConnectionWithKey(host, "")
}

// FixAllKeyPermissions fixes permissions for all SSH keys in ~/.ssh directory
func FixAllKeyPermissions() (int, error) {
	if platform.IsWindows() {
		// Windows uses ACLs; only the key actually used is fixed
		// (ForceFixKeyPermissions) instead of rewriting every key's ACL.
		return 0, nil
	}
	keys, err := ListPrivateKeys()
	if err != nil {
		return 0, err
	}

	fixed := 0
	for _, key := range keys {
		info, err := os.Stat(key)
		if err != nil {
			continue
		}
		// Only count (and touch) keys other users can access
		if info.Mode().Perm()&0077 == 0 {
			continue
		}
		if err := os.Chmod(key, 0600); err == nil {
			fixed++
		}
	}

	return fixed, nil
}

// ForceFixKeyPermissions uses chmod command to fix permissions (more reliable)
func ForceFixKeyPermissions(keyPath string) bool {
	keyPath = platform.ExpandPath(keyPath)

	// Check if file exists
	if _, err := os.Stat(keyPath); err != nil {
		return false
	}

	// Use chmod command directly for more reliable permission fixing
	if !platform.IsWindows() {
		// Fix private key permissions (600)
		_, _ = shell.Exec("chmod", "600", keyPath)

		// Fix public key permissions (644) if exists
		pubPath := keyPath + ".pub"
		if platform.FileExists(pubPath) {
			_, _ = shell.Exec("chmod", "644", pubPath)
		}
		return true
	}

	// On Windows chmod only toggles the read-only flag. OpenSSH for Windows
	// checks the file ACL instead and refuses keys other users can read
	// ("UNPROTECTED PRIVATE KEY FILE"), so restrict the ACL to the current user.
	_ = os.Chmod(keyPath, 0600)
	return restrictWindowsKeyACL(keyPath) == nil
}

// restrictWindowsKeyACL removes inherited permissions from a private key and
// grants full control to the current user only (the fix OpenSSH documents).
func restrictWindowsKeyACL(keyPath string) error {
	if !platform.IsWindows() {
		return nil
	}
	user := os.Getenv("USERNAME")
	if user == "" {
		return fmt.Errorf("USERNAME is not set")
	}
	if domain := os.Getenv("USERDOMAIN"); domain != "" {
		user = domain + "\\" + user
	}
	if out, err := shell.Exec("icacls", keyPath, "/inheritance:r", "/grant:r", user+":F"); err != nil {
		return fmt.Errorf("icacls failed: %v: %s", err, strings.TrimSpace(out))
	}
	return nil
}

// EnsureSSHDirPermissions ensures ~/.ssh directory and config have correct permissions
func EnsureSSHDirPermissions() {
	sshDir := platform.GetSSHDir()

	if !platform.IsWindows() {
		// Fix SSH directory permissions (700)
		_, _ = shell.Exec("chmod", "700", sshDir)

		// Fix SSH config permissions (600) if exists
		configPath := sshDir + "/config"
		if platform.FileExists(configPath) {
			_, _ = shell.Exec("chmod", "600", configPath)
		}
	}
}

// TestConnectionWithKey tests SSH connection to a host using a specific SSH key
func TestConnectionWithKey(host, keyPath string) (bool, string, error) {
	if host == "" {
		host = "github.com"
	}

	// First, fix permissions for ALL SSH keys to avoid "bad permissions" errors
	// This is critical because SSH will scan all keys and fail if any has bad permissions
	FixAllKeyPermissions()

	// Also ensure SSH directory and config have correct permissions
	EnsureSSHDirPermissions()

	args := []string{
		"-T",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ConnectTimeout=10",
		"-o", "BatchMode=yes",
		"-o", "LogLevel=ERROR", // Suppress warnings
	}

	// If keyPath is provided, use it exclusively
	if keyPath != "" {
		keyPath = platform.ExpandPath(keyPath)

		// Force fix permissions using chmod command (more reliable than os.Chmod)
		ForceFixKeyPermissions(keyPath)

		// IMPORTANT: These options ensure ONLY the specified key is used
		// -F /dev/null - Ignore SSH config file completely (Linux/Mac)
		// -F NUL - Ignore SSH config file completely (Windows)
		// IdentitiesOnly=yes - Only use identities specified on command line
		// IdentityAgent=none - Disable ssh-agent to prevent using other keys
		if platform.IsWindows() {
			args = append(args, "-F", "NUL")
		} else {
			args = append(args, "-F", "/dev/null")
		}
		args = append(args, "-o", "IdentitiesOnly=yes")
		args = append(args, "-o", "IdentityAgent=none") // Disable ssh-agent
		args = append(args, "-i", keyPath)
	}

	// A self-hosted domain may carry a port ("git.example.org:2222")
	if h, port, found := strings.Cut(host, ":"); found && port != "" {
		host = h
		args = append(args, "-p", port)
	}
	args = append(args, fmt.Sprintf("git@%s", host))

	output, err := shell.Exec("ssh", args...)

	// SSH -T returns exit code 1 for successful auth on GitHub/GitLab/Gitea
	// Check output for success patterns
	if ok, msg := ParseAuthOutput(output); ok {
		return true, msg, nil
	}

	if err != nil {
		if strings.TrimSpace(output) == "" {
			// ssh prints nothing at LogLevel=ERROR when the connection is
			// dropped (firewall, blocked port 22, unreachable host)
			output = fmt.Sprintf("ssh to %s gave no response (%v); check network access to SSH port %s", host, err, sshPortOf(args))
		}
		return false, strings.TrimSpace(output), err
	}

	return false, output, nil
}

var authSuccessPatterns = regexp.MustCompile("(?i)" + strings.Join([]string{
	// GitHub / Gitea
	`successfully authenticated`,
	// GitLab
	`Welcome to GitLab`,
	// Bitbucket
	`logged in as`,
	`authenticated via`,
	// Gitea
	`Hi there,`,
	`Welcome to Gitea`,
	`You can use git`,
	// Codeberg (Gitea-based)
	`Welcome to Codeberg`,
	// Generic
	`authentication succeeded`,
}, "|"))

// Ordered from most to least specific; the first match wins.
var authUserPatterns = []*regexp.Regexp{
	regexp.MustCompile(`Hi there,?\s+([^!\s]+)!`),               // Gitea
	regexp.MustCompile(`Hi\s+([^!,\s]+)[!,]`),                   // GitHub
	regexp.MustCompile(`logged in as\s+([\w.@-]+?)\.?(?:\s|$)`), // Bitbucket
	regexp.MustCompile(`Welcome to \w+,?\s*@([\w.-]+)!`),        // GitLab
}

// ParseAuthOutput inspects the output of "ssh -T git@host" and reports
// whether authentication succeeded, with a human readable message.
func ParseAuthOutput(output string) (bool, string) {
	if !authSuccessPatterns.MatchString(output) {
		return false, ""
	}
	for _, re := range authUserPatterns {
		if m := re.FindStringSubmatch(output); len(m) > 1 {
			if username := strings.TrimSpace(m[1]); username != "" {
				return true, fmt.Sprintf("Successfully authenticated as %s", username)
			}
		}
	}
	return true, "Successfully authenticated"
}

// looksLikePrivateKey reports whether the file starts with a PEM private key header
func looksLikePrivateKey(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	buf := make([]byte, 64)
	n, _ := io.ReadFull(f, buf)
	head := string(buf[:n])
	return strings.HasPrefix(head, "-----BEGIN ") && strings.Contains(head, "PRIVATE KEY")
}

// ListPrivateKeys returns a list of SSH private keys in the SSH directory
func ListPrivateKeys() ([]string, error) {
	sshDir := platform.GetSSHDir()

	entries, err := os.ReadDir(sshDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}

	excludeFiles := map[string]bool{
		"known_hosts":      true,
		"known_hosts.old":  true,
		"config":           true,
		"authorized_keys":  true,
		"authorized_keys2": true,
	}

	var keys []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()

		// Skip excluded files
		if excludeFiles[name] {
			continue
		}

		// Skip public keys
		if strings.HasSuffix(name, ".pub") {
			continue
		}

		fullPath := filepath.Join(sshDir, name)

		// Only real private keys: other files in ~/.ssh (backups, notes,
		// "environment", ...) must not be listed or have their mode changed.
		if !looksLikePrivateKey(fullPath) {
			continue
		}

		keys = append(keys, fullPath)
	}

	return keys, nil
}

// SuggestKeyFilenames suggests destination filenames for SSH keys
func SuggestKeyFilenames(username, label string) []string {
	base := username
	if base == "" {
		base = label
	}
	if base == "" {
		base = "github"
	}

	// Clean the base name
	base = strings.ToLower(base)
	base = regexp.MustCompile(`[^a-zA-Z0-9_-]+`).ReplaceAllString(base, "")

	candidates := []string{
		fmt.Sprintf("id_ed25519_%s", base),
		fmt.Sprintf("id_ecdsa_%s", base),
		fmt.Sprintf("id_rsa_%s", base),
		"id_ed25519_github",
	}

	// Remove duplicates
	seen := make(map[string]bool)
	var unique []string
	for _, c := range candidates {
		if !seen[c] {
			seen[c] = true
			unique = append(unique, c)
		}
	}

	return unique
}

// sshPortOf returns the -p value in args, or "22"
func sshPortOf(args []string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-p" {
			return args[i+1]
		}
	}
	return "22"
}
