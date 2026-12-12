//go:build windows

package uninstall

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// removeExecutable deletes the binary. Windows refuses to delete a running
// .exe, so when ghox uninstalls itself the file is renamed aside and a hidden
// cmd.exe deletes it (and the then-empty install directory) right after ghox
// exits.
func removeExecutable(path, installDir string) error {
	err := os.Remove(path)
	if err == nil || os.IsNotExist(err) {
		return nil
	}

	self, _ := os.Executable()
	if self == "" || !strings.EqualFold(filepath.Clean(self), filepath.Clean(path)) {
		return err
	}

	pending := path + ".uninstall"
	_ = os.Remove(pending)
	if renameErr := os.Rename(path, pending); renameErr != nil {
		return fmt.Errorf("%v (rename: %v)", err, renameErr)
	}

	script := fmt.Sprintf(`/C ping -n 3 127.0.0.1 >NUL & del /F /Q "%s"`, pending)
	if installDir != "" {
		script += fmt.Sprintf(` & rmdir "%s" 2>NUL`, installDir)
	}
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       "cmd.exe " + script,
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS,
	}
	if startErr := cmd.Start(); startErr != nil {
		return fmt.Errorf("binary moved to %s but could not schedule its deletion: %v", pending, startErr)
	}
	_ = cmd.Process.Release()
	return nil
}

// removeFromUserPath removes dir from the user's PATH (HKCU\Environment),
// which is where scripts/install.ps1 adds it.
func removeFromUserPath(dir string) (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer key.Close()

	current, valType, err := key.GetStringValue("Path")
	if err == registry.ErrNotExist {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	updated, changed := removePathEntry(current, dir)
	if !changed {
		return false, nil
	}

	if valType == registry.EXPAND_SZ {
		err = key.SetExpandStringValue("Path", updated)
	} else {
		err = key.SetStringValue("Path", updated)
	}
	if err != nil {
		return false, err
	}

	broadcastEnvironmentChange()
	return true, nil
}

// broadcastEnvironmentChange tells Explorer (and new terminals it starts)
// that the user environment changed.
func broadcastEnvironmentChange() {
	const hwndBroadcast = 0xffff
	const wmSettingChange = 0x001A
	const smtoAbortIfHung = 0x0002

	env, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	proc := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	if proc.Find() != nil {
		return
	}
	var result uintptr
	_, _, _ = proc.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 5000, uintptr(unsafe.Pointer(&result)))
}
