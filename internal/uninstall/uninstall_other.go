//go:build !windows

package uninstall

import "os"

// removeExecutable deletes the binary. Unix allows deleting a running
// executable, so nothing special is needed.
func removeExecutable(path, _ string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// removeFromUserPath is only meaningful on Windows.
func removeFromUserPath(string) (bool, error) {
	return false, nil
}
