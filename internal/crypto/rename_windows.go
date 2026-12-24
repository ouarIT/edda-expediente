//go:build windows

package crypto

import (
	"errors"
	"os"
	"syscall"
	"time"
)

const (
	winErrAccessDenied     syscall.Errno = 5  // ERROR_ACCESS_DENIED
	winErrSharingViolation syscall.Errno = 32 // ERROR_SHARING_VIOLATION
)

// RenameFile replaces newPath with oldPath, retrying briefly on Windows when NTFS
// returns transient ERROR_ACCESS_DENIED or ERROR_SHARING_VIOLATION (for example,
// concurrent atomic writes or antivirus/cloud-sync inspection).
func RenameFile(oldPath, newPath string) error {
	return renameWithRetry(oldPath, newPath, os.Rename, isTransientWindowsRenameErr, time.Sleep)
}

func isTransientWindowsRenameErr(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	return errno == winErrAccessDenied || errno == winErrSharingViolation
}
