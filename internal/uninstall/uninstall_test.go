package uninstall

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func setup(t *testing.T) (*Service, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("unix layout")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, ".config"))

	s := NewService()
	// Never touch the real system: point the binary at a temp install dir
	s.installDir = filepath.Join(home, "bin")
	s.binaryPath = filepath.Join(s.installDir, "ghox")
	return s, home
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestNewServiceUsesGhoxPaths(t *testing.T) {
	s, home := setup(t)
	if want := filepath.Join(home, ".config", "ghox"); s.GetConfigPath() != want {
		t.Errorf("config path = %q, want %q", s.GetConfigPath(), want)
	}
	if len(s.legacyConfigs) != 2 {
		t.Errorf("expected the ghe and github-switch legacy dirs, got %v", s.legacyConfigs)
	}
}

func TestPurgeRemovesAllConfigDirsAndReportsThem(t *testing.T) {
	s, home := setup(t)
	touch(t, s.binaryPath)
	touch(t, filepath.Join(s.configPath, "config.json"))
	touch(t, filepath.Join(home, ".config", "ghe", "config.json"))
	touch(t, filepath.Join(home, ".config", "github-switch", "config.json"))
	touch(t, filepath.Join(home, ".ghox", "backup", "ghox.backup"))

	result := s.Execute(Options{Purge: true})
	if !result.Success || !result.BinaryRemoved || !result.ConfigRemoved {
		t.Fatalf("unexpected result: %+v", result)
	}
	for _, p := range []string{
		s.binaryPath,
		s.configPath,
		filepath.Join(home, ".config", "ghe"),
		filepath.Join(home, ".config", "github-switch"),
		filepath.Join(home, ".ghox"),
	} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s should have been removed", p)
		}
	}
	// RemovedFiles must list what was removed (it used to be empty because
	// existence was checked after deletion)
	if len(result.RemovedFiles) != 5 {
		t.Errorf("RemovedFiles = %v, want 5 entries", result.RemovedFiles)
	}
}

func TestUninstallKeepsConfigByDefault(t *testing.T) {
	s, _ := setup(t)
	touch(t, s.binaryPath)
	touch(t, filepath.Join(s.configPath, "config.json"))

	result := s.Execute(Options{Force: true})
	if !result.BinaryRemoved || result.ConfigRemoved {
		t.Fatalf("unexpected result: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(s.configPath, "config.json")); err != nil {
		t.Error("config must be preserved without --purge")
	}
}

func TestDryRunRemovesNothing(t *testing.T) {
	s, _ := setup(t)
	touch(t, s.binaryPath)
	touch(t, filepath.Join(s.configPath, "config.json"))

	result := s.Execute(Options{Purge: true, DryRun: true})
	if len(result.RemovedFiles) != 2 {
		t.Errorf("dry run should list 2 files, got %v", result.RemovedFiles)
	}
	if _, err := os.Stat(s.binaryPath); err != nil {
		t.Error("dry run removed the binary")
	}
	if !s.ConfigExists() || !s.BinaryExists() {
		t.Error("dry run changed the file system")
	}
}

func TestRemovePathEntry(t *testing.T) {
	in := `C:\Windows;C:\Users\me\AppData\Local\ghox\;"c:\users\ME\appdata\local\GHOX";D:\tools`
	got, changed := removePathEntry(in, `C:\Users\me\AppData\Local\ghox`)
	if !changed || got != `C:\Windows;D:\tools` {
		t.Errorf("removePathEntry = %q, %v", got, changed)
	}
	if _, changed := removePathEntry(`C:\Windows`, `C:\Users\me\ghox`); changed {
		t.Error("unrelated PATH reported as changed")
	}
	if _, changed := removePathEntry(`C:\Windows;;`, ""); changed {
		t.Error("empty dir must not remove empty entries")
	}
}
