package platform

import (
	"path/filepath"
	"testing"
)

func TestExpandWindowsEnv(t *testing.T) {
	t.Setenv("GHOX_TEST_DIR", `C:\Users\me`)
	got := expandWindowsEnv(`%GHOX_TEST_DIR%\.ssh\key`)
	if got != `C:\Users\me\.ssh\key` {
		t.Errorf("expandWindowsEnv = %q", got)
	}
	if got := expandWindowsEnv(`%GHOX_DOES_NOT_EXIST%\x`); got != `%GHOX_DOES_NOT_EXIST%\x` {
		t.Errorf("unknown variables must be kept, got %q", got)
	}
}

func TestExpandPathTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	if got := ExpandPath("~"); got != home {
		t.Errorf("ExpandPath(~) = %q, want %q", got, home)
	}
	if got := ExpandPath("~/.ssh/id"); got != filepath.Join(home, ".ssh", "id") {
		t.Errorf("ExpandPath(~/.ssh/id) = %q", got)
	}
}

func TestGetConfigDirUsesXDG(t *testing.T) {
	if IsWindows() {
		t.Skip("XDG_CONFIG_HOME is not used on Windows")
	}
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("APPDATA", xdg)
	if got := GetConfigDir("ghox"); got != filepath.Join(xdg, "ghox") {
		t.Errorf("GetConfigDir = %q", got)
	}
}
