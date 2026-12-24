//go:build !windows

package crypto

import "os"

// RenameFile replaces newPath with oldPath atomically on POSIX systems.
func RenameFile(oldPath, newPath string) error {
	return os.Rename(oldPath, newPath)
}
