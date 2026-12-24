package crypto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func testArgon2Params() Argon2Params {
	return Argon2Params{
		Time:      1,
		MemoryKiB: 16 * 1024,
		Threads:   1,
	}
}

func TestEnvelopeInitUnlockRecoverAndChangePassword(t *testing.T) {
	vaultDir := t.TempDir()
	initialPassword := []byte("clave-ficticia-prueba-01!")

	created, err := InitVaultSlots(vaultDir, initialPassword, testArgon2Params())
	if err != nil {
		t.Fatalf("InitVaultSlots failed: %v", err)
	}
	defer created.Zeroize()

	if len(created.DEK) != DEKSize {
		t.Fatalf("expected DEK length %d, got %d", DEKSize, len(created.DEK))
	}
	if !strings.HasPrefix(created.AgePrivateKey, "AGE-SECRET-KEY-1") {
		t.Fatalf("unexpected age private key prefix")
	}
	if !strings.HasPrefix(created.AgePublicKey, "age1") {
		t.Fatalf("unexpected age public key prefix")
	}

	// Re-initializing over an existing vault dir must fail without clobbering slots.
	if _, err := InitVaultSlots(vaultDir, initialPassword, testArgon2Params()); !errors.Is(err, ErrSlotsAlreadyExist) {
		t.Fatalf("expected ErrSlotsAlreadyExist, got %v", err)
	}

	// Unlock via Slot 1 (password).
	unlockedPwd, err := UnlockWithPassword(vaultDir, initialPassword)
	if err != nil {
		t.Fatalf("UnlockWithPassword failed: %v", err)
	}
	defer unlockedPwd.Zeroize()

	if !bytes.Equal(unlockedPwd.DEK, created.DEK) {
		t.Fatal("DEK mismatch from password slot")
	}
	if unlockedPwd.AgePrivateKey != created.AgePrivateKey {
		t.Fatal("age private key mismatch from password slot")
	}

	// Wrong password must fail.
	if _, err := UnlockWithPassword(vaultDir, []byte("clave-incorrecta")); err == nil {
		t.Fatal("expected error with wrong password")
	}

	// Unlock via Slot 2 (printed recovery key).
	unlockedRec, err := UnlockWithRecoveryKey(vaultDir, created.AgePrivateKey)
	if err != nil {
		t.Fatalf("UnlockWithRecoveryKey failed: %v", err)
	}
	defer unlockedRec.Zeroize()

	if !bytes.Equal(unlockedRec.DEK, created.DEK) {
		t.Fatal("DEK mismatch from recovery slot")
	}

	// Change password without changing DEK or invalidating printed recovery key.
	newPassword := []byte("nueva-clave-ficticia-prueba-02!")
	if err := ChangeMasterPassword(vaultDir, unlockedPwd, newPassword, testArgon2Params()); err != nil {
		t.Fatalf("ChangeMasterPassword failed: %v", err)
	}
	if _, err := UnlockWithPassword(vaultDir, initialPassword); err == nil {
		t.Fatal("old password should fail after password change")
	}

	unlockedNew, err := UnlockWithPassword(vaultDir, newPassword)
	if err != nil {
		t.Fatalf("UnlockWithPassword with new password failed: %v", err)
	}
	defer unlockedNew.Zeroize()

	if !bytes.Equal(unlockedNew.DEK, created.DEK) {
		t.Fatal("DEK changed unexpectedly on password rotation")
	}

	// Printed recovery key must still work after password rotation.
	unlockedRecAfter, err := UnlockWithRecoveryKey(vaultDir, created.AgePrivateKey)
	if err != nil {
		t.Fatalf("UnlockWithRecoveryKey failed after password change: %v", err)
	}
	defer unlockedRecAfter.Zeroize()

	if !bytes.Equal(unlockedRecAfter.DEK, created.DEK) {
		t.Fatal("DEK mismatch from recovery slot after password change")
	}
}

func TestArgon2ParamsValidationBounds(t *testing.T) {
	if err := ValidateArgon2Params(DefaultArgon2Params()); err != nil {
		t.Fatalf("DefaultArgon2Params must be valid: %v", err)
	}

	cases := []struct {
		name   string
		params Argon2Params
	}{
		{"zero_time", Argon2Params{Time: 0, MemoryKiB: 16 * 1024, Threads: 1}},
		{"excessive_time", Argon2Params{Time: MaxArgon2Time + 1, MemoryKiB: 16 * 1024, Threads: 1}},
		{"low_memory", Argon2Params{Time: 1, MemoryKiB: MinArgon2MemoryKiB - 1, Threads: 1}},
		{"excessive_memory_oom", Argon2Params{Time: 1, MemoryKiB: MaxArgon2MemoryKiB + 1, Threads: 1}},
		{"zero_threads", Argon2Params{Time: 1, MemoryKiB: 16 * 1024, Threads: 0}},
		{"excessive_threads", Argon2Params{Time: 1, MemoryKiB: 16 * 1024, Threads: MaxArgon2Threads + 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateArgon2Params(tc.params); err == nil {
				t.Fatalf("expected error for %s (%+v)", tc.name, tc.params)
			}
		})
	}
}

func TestSlot1TamperingAndHeaderValidation(t *testing.T) {
	vaultDir := t.TempDir()
	pwd := []byte("clave-tamper-01!")

	keys, err := InitVaultSlots(vaultDir, pwd, testArgon2Params())
	if err != nil {
		t.Fatalf("InitVaultSlots: %v", err)
	}
	defer keys.Zeroize()

	slotPath := filepath.Join(vaultDir, PasswordSlotFilename)
	orig, err := os.ReadFile(slotPath)
	if err != nil {
		t.Fatalf("read slot1: %v", err)
	}

	writeAndExpectFail := func(t *testing.T, mutated []byte) {
		t.Helper()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, PasswordSlotFilename), mutated, 0o600); err != nil {
			t.Fatalf("write mutated slot1: %v", err)
		}
		if _, err := UnlockWithPassword(dir, pwd); err == nil {
			t.Fatal("expected UnlockWithPassword to fail on mutated slot")
		}
	}

	t.Run("truncated", func(t *testing.T) {
		writeAndExpectFail(t, orig[:30])
	})

	t.Run("invalid_magic", func(t *testing.T) {
		mut := append([]byte(nil), orig...)
		mut[0] ^= 0xFF
		writeAndExpectFail(t, mut)
	})

	t.Run("unsupported_version", func(t *testing.T) {
		mut := append([]byte(nil), orig...)
		binary.BigEndian.PutUint16(mut[8:10], 99)
		writeAndExpectFail(t, mut)
	})

	t.Run("argon2_memory_above_max_rejected_before_kdf", func(t *testing.T) {
		mut := append([]byte(nil), orig...)
		// 4 GiB in KiB: must fail immediately in bounds check, never allocate!
		binary.BigEndian.PutUint32(mut[14:18], 4*1024*1024)
		writeAndExpectFail(t, mut)
	})

	t.Run("argon2_time_above_max_rejected_before_kdf", func(t *testing.T) {
		mut := append([]byte(nil), orig...)
		binary.BigEndian.PutUint32(mut[10:14], 1000)
		writeAndExpectFail(t, mut)
	})

	t.Run("aad_tampering_time_within_bounds", func(t *testing.T) {
		mut := append([]byte(nil), orig...)
		// Bump Time from 1 to 2 (still within bounds, but AAD changes -> AEAD auth fails).
		binary.BigEndian.PutUint32(mut[10:14], 2)
		writeAndExpectFail(t, mut)
	})

	t.Run("aad_tampering_salt", func(t *testing.T) {
		mut := append([]byte(nil), orig...)
		mut[20] ^= 0x01
		writeAndExpectFail(t, mut)
	})

	t.Run("ciphertext_tampering", func(t *testing.T) {
		mut := append([]byte(nil), orig...)
		mut[len(mut)-1] ^= 0x01
		writeAndExpectFail(t, mut)
	})
}

func TestRecoveryKeyErrorsAndKeyBinding(t *testing.T) {
	vaultDir := t.TempDir()
	pwd := []byte("clave-binding-01!")

	keys, err := InitVaultSlots(vaultDir, pwd, testArgon2Params())
	if err != nil {
		t.Fatalf("InitVaultSlots: %v", err)
	}
	defer keys.Zeroize()

	otherKeys, err := GenerateVaultKeys()
	if err != nil {
		t.Fatalf("GenerateVaultKeys: %v", err)
	}
	defer otherKeys.Zeroize()

	// Wrong recovery key must fail.
	if _, err := UnlockWithRecoveryKey(vaultDir, otherKeys.AgePrivateKey); err == nil {
		t.Fatal("expected error unlocking with wrong recovery key")
	}

	// Malformed recovery key must fail.
	if _, err := UnlockWithRecoveryKey(vaultDir, "NOT-AN-AGE-KEY"); err == nil {
		t.Fatal("expected error unlocking with malformed recovery key")
	}

	// VerifyVaultKeys succeeds with genuine keys and fails with mismatched keys.
	if err := VerifyVaultKeys(vaultDir, keys); err != nil {
		t.Fatalf("VerifyVaultKeys failed for valid keys: %v", err)
	}
	if err := VerifyVaultKeys(vaultDir, otherKeys); err == nil {
		t.Fatal("expected VerifyVaultKeys to fail for unrelated keys")
	}

	mismatchedPub := &VaultKeys{
		DEK:           append([]byte(nil), keys.DEK...),
		AgePrivateKey: keys.AgePrivateKey,
		AgePublicKey:  otherKeys.AgePublicKey,
	}
	if err := VerifyVaultKeys(vaultDir, mismatchedPub); err == nil {
		t.Fatal("expected VerifyVaultKeys to fail when public key does not match private key")
	}

	mismatchedDEK := &VaultKeys{
		DEK:           bytes.Repeat([]byte{0x11}, DEKSize),
		AgePrivateKey: keys.AgePrivateKey,
		AgePublicKey:  keys.AgePublicKey,
	}
	if err := VerifyVaultKeys(vaultDir, mismatchedDEK); err == nil {
		t.Fatal("expected VerifyVaultKeys to fail when DEK does not match recovery slot")
	}

	// ChangeMasterPassword must reject keys that do not belong to vaultDir.
	if err := ChangeMasterPassword(vaultDir, otherKeys, []byte("nueva-clave"), testArgon2Params()); err == nil {
		t.Fatal("expected ChangeMasterPassword to reject foreign keys")
	}

	// ChangeMasterPassword must reject weak/out-of-bounds Argon2 params.
	if err := ChangeMasterPassword(vaultDir, keys, []byte("nueva-clave"), Argon2Params{Time: 1, MemoryKiB: 1024, Threads: 1}); err == nil {
		t.Fatal("expected ChangeMasterPassword to reject weak Argon2 params")
	}
}

func TestChangeMasterPasswordWriteFailurePreservesSlot(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod read-only directory test requires non-root POSIX")
	}

	vaultDir := t.TempDir()
	pwd := []byte("clave-ro-01!")

	keys, err := InitVaultSlots(vaultDir, pwd, testArgon2Params())
	if err != nil {
		t.Fatalf("InitVaultSlots: %v", err)
	}
	defer keys.Zeroize()

	if err := os.Chmod(vaultDir, 0o500); err != nil {
		t.Fatalf("chmod vaultDir: %v", err)
	}
	defer os.Chmod(vaultDir, 0o700)

	if err := ChangeMasterPassword(vaultDir, keys, []byte("nueva-clave-02!"), testArgon2Params()); err == nil {
		t.Fatal("expected ChangeMasterPassword to fail in read-only directory")
	}

	// Original slot must still unlock with original password.
	unlocked, err := UnlockWithPassword(vaultDir, pwd)
	if err != nil {
		t.Fatalf("original password should still unlock after failed ChangeMasterPassword: %v", err)
	}
	unlocked.Zeroize()
}

func TestAtomicWriteFileConcurrentNoTmpCollision(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "concurrent.bin")

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			data := bytes.Repeat([]byte{byte(idx + 1)}, 128)
			if err := AtomicWriteFile(target, data, 0o600); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent AtomicWriteFile failed: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "concurrent.bin" {
		t.Fatalf("expected only target file left behind, got %d entries", len(entries))
	}
}

func TestValidateMasterPasswordAndGenerateDEKWithIdentity(t *testing.T) {
	if err := ValidateMasterPassword([]byte("")); err == nil {
		t.Fatal("expected error for empty password")
	}
	if err := ValidateMasterPassword([]byte("        ")); err == nil {
		t.Fatal("expected error for whitespace-only password")
	}
	if err := ValidateMasterPassword([]byte("1234567")); err == nil {
		t.Fatal("expected error for 7-char password")
	}
	if err := ValidateMasterPassword([]byte("12345678")); err != nil {
		t.Fatalf("expected 8-char password to pass, got %v", err)
	}
	if _, err := InitVaultSlots(t.TempDir(), []byte("corta"), testArgon2Params()); err == nil {
		t.Fatal("InitVaultSlots must reject password shorter than MinMasterPasswordLength")
	}

	orig, err := GenerateVaultKeys()
	if err != nil {
		t.Fatalf("GenerateVaultKeys: %v", err)
	}
	defer orig.Zeroize()

	rotated, err := GenerateDEKWithIdentity(orig.AgePrivateKey)
	if err != nil {
		t.Fatalf("GenerateDEKWithIdentity: %v", err)
	}
	defer rotated.Zeroize()

	if bytes.Equal(rotated.DEK, orig.DEK) {
		t.Fatal("expected fresh DEK")
	}
	if rotated.AgePrivateKey != orig.AgePrivateKey || rotated.AgePublicKey != orig.AgePublicKey {
		t.Fatal("expected age identity to be preserved")
	}
}

func TestRenameWithRetry(t *testing.T) {
	transientErr := errors.New("transient access denied")
	fatalErr := errors.New("permanent error")
	isTransient := func(err error) bool { return errors.Is(err, transientErr) }

	t.Run("succeeds_after_transient_errors", func(t *testing.T) {
		attempts := 0
		sleeps := 0
		err := renameWithRetry("a", "b", func(_, _ string) error {
			attempts++
			if attempts < 4 {
				return transientErr
			}
			return nil
		}, isTransient, func(d time.Duration) {
			if d <= 0 {
				t.Fatalf("expected positive backoff, got %v", d)
			}
			sleeps++
		})
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if attempts != 4 || sleeps != 3 {
			t.Fatalf("got attempts=%d sleeps=%d, want 4 and 3", attempts, sleeps)
		}
	})

	t.Run("fails_immediately_on_non_transient_error", func(t *testing.T) {
		attempts := 0
		sleeps := 0
		err := renameWithRetry("a", "b", func(_, _ string) error {
			attempts++
			return fatalErr
		}, isTransient, func(time.Duration) {
			sleeps++
		})
		if !errors.Is(err, fatalErr) {
			t.Fatalf("expected fatalErr, got %v", err)
		}
		if attempts != 1 || sleeps != 0 {
			t.Fatalf("got attempts=%d sleeps=%d, want 1 and 0", attempts, sleeps)
		}
	})

	t.Run("exhausts_max_attempts", func(t *testing.T) {
		attempts := 0
		sleeps := 0
		err := renameWithRetry("a", "b", func(_, _ string) error {
			attempts++
			return transientErr
		}, isTransient, func(time.Duration) {
			sleeps++
		})
		if !errors.Is(err, transientErr) {
			t.Fatalf("expected transientErr, got %v", err)
		}
		if attempts != maxRenameAttempts || sleeps != maxRenameAttempts-1 {
			t.Fatalf("got attempts=%d sleeps=%d, want %d and %d", attempts, sleeps, maxRenameAttempts, maxRenameAttempts-1)
		}
	})
}

func FuzzParseSlot1(f *testing.F) {
	validHeader := make([]byte, 0, slot1HeaderLen+24+32)
	validHeader = append(validHeader, []byte(slot1Magic)...)
	validHeader = binary.BigEndian.AppendUint16(validHeader, slot1Version)
	validHeader = binary.BigEndian.AppendUint32(validHeader, 1)
	validHeader = binary.BigEndian.AppendUint32(validHeader, MinArgon2MemoryKiB)
	validHeader = append(validHeader, 1)
	validHeader = append(validHeader, make([]byte, saltSize+24+32)...)

	f.Add([]byte{})
	f.Add([]byte("EDDASLT1"))
	f.Add(validHeader)

	f.Fuzz(func(t *testing.T, data []byte) {
		parsed, err := parseSlot1(data)
		if err != nil {
			return
		}
		if err := ValidateArgon2Params(parsed.params); err != nil {
			t.Fatalf("parseSlot1 returned invalid argon2 params: %v", err)
		}
		if len(parsed.salt) != saltSize || len(parsed.aad) != slot1HeaderLen {
			t.Fatalf("unexpected parsed slice lengths: salt=%d aad=%d", len(parsed.salt), len(parsed.aad))
		}
	})
}
