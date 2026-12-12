package update

import (
	"fmt"
	"runtime"
	"strings"
)

// SupportedPlatforms lists all supported OS/Arch combinations
var SupportedPlatforms = []struct {
	OS   string
	Arch string
}{
	{"linux", "amd64"},
	{"linux", "arm64"},
	{"darwin", "amd64"},
	{"darwin", "arm64"},
	{"windows", "amd64"},
	{"windows", "arm64"},
}

// GetAssetName constructs the asset filename for a given platform
func GetAssetName(os, arch string) string {
	ext := ".tar.gz"
	if os == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("ghox-%s-%s%s", os, arch, ext)
}

// GetCurrentAssetName returns the asset name for the current platform
func GetCurrentAssetName() string {
	return GetAssetName(runtime.GOOS, runtime.GOARCH)
}

// SelectAsset finds the matching asset for the current platform from a release
func SelectAsset(release *ReleaseInfo) (*Asset, error) {
	return SelectAssetForPlatform(release, runtime.GOOS, runtime.GOARCH)
}

// SelectAssetForPlatform finds the matching asset for a specific platform
func SelectAssetForPlatform(release *ReleaseInfo, os, arch string) (*Asset, error) {
	expectedName := GetAssetName(os, arch)

	for i := range release.Assets {
		if release.Assets[i].Name == expectedName {
			return &release.Assets[i], nil
		}
	}

	// Try alternative naming patterns, including the pre-rename "ghex" names.
	// Only real archives qualify (not checksum or signature files that share
	// the same prefix).
	ext := GetArchiveExtension(os)
	var alternatives []string
	for _, name := range []string{DefaultBinaryName, LegacyBinaryName} {
		alternatives = append(alternatives,
			fmt.Sprintf("%s_%s_%s", name, os, arch),
			fmt.Sprintf("%s-%s-%s", name, os, arch),
		)
	}

	for _, alt := range alternatives {
		for i := range release.Assets {
			assetName := release.Assets[i].Name
			if strings.HasPrefix(assetName, alt) && strings.HasSuffix(assetName, ext) {
				return &release.Assets[i], nil
			}
		}
	}

	return nil, fmt.Errorf("%w: %s/%s", ErrAssetNotFound, os, arch)
}

// IsSupportedPlatform checks if the given OS/Arch combination is supported
func IsSupportedPlatform(os, arch string) bool {
	for _, p := range SupportedPlatforms {
		if p.OS == os && p.Arch == arch {
			return true
		}
	}
	return false
}

// GetCurrentPlatform returns the current OS and architecture
func GetCurrentPlatform() (os, arch string) {
	return runtime.GOOS, runtime.GOARCH
}

// GetPlatformDisplayName returns a human-readable platform name
func GetPlatformDisplayName(os, arch string) string {
	osName := os
	switch os {
	case "darwin":
		osName = "macOS"
	case "linux":
		osName = "Linux"
	case "windows":
		osName = "Windows"
	}

	archName := arch
	switch arch {
	case "amd64":
		archName = "x64"
	case "arm64":
		archName = "ARM64"
	}

	return fmt.Sprintf("%s %s", osName, archName)
}

// GetArchiveExtension returns the archive extension for a given OS
func GetArchiveExtension(os string) string {
	if os == "windows" {
		return ".zip"
	}
	return ".tar.gz"
}
