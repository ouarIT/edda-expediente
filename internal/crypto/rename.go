package crypto

import (
	"crypto/rand"
	"time"
)

const maxRenameAttempts = 20

func renameWithRetry(
	oldPath, newPath string,
	renameFn func(string, string) error,
	isTransient func(error) bool,
	sleepFn func(time.Duration),
) error {
	var err error
	for attempt := 0; attempt < maxRenameAttempts; attempt++ {
		err = renameFn(oldPath, newPath)
		if err == nil || !isTransient(err) || attempt == maxRenameAttempts-1 {
			return err
		}
		sleepFn(renameBackoff(attempt))
	}
	return err
}

func renameBackoff(attempt int) time.Duration {
	base := time.Duration(attempt+1) * 5 * time.Millisecond
	if base > 50*time.Millisecond {
		base = 50 * time.Millisecond
	}
	var b [1]byte
	_, _ = rand.Read(b[:])
	// Add 0..15ms jitter to avoid lockstep retries across concurrent callers.
	return base + time.Duration(b[0]%16)*time.Millisecond
}
