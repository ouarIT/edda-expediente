// Package auth manages vault directory resolution, encrypted session lifecycle,
// and safe unlocking/locking (zeroizing in-memory keys and closing SQLite handles cleanly).
// Inactivity auto-lock will be layered onto Manager in the MVP milestone (ADR-0003).
package auth
