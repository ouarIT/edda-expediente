package crypto

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"filippo.io/age"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	// DEKSize is the 64-byte (512-bit) key length required by ncruces/go-sqlite3/vfs/xts for AES-256-XTS.
	DEKSize = 64

	// MinMasterPasswordLength is the minimum length (in runes) enforced by the backend
	// when creating, rotating, or restoring a master password.
	MinMasterPasswordLength = 8

	// PasswordSlotFilename stores Slot 1: DEK + age private key encrypted with an Argon2id-derived KEK.
	PasswordSlotFilename = "slot_password.bin"
	// RecoverySlotFilename stores Slot 2: DEK encrypted with the vault age public key.
	RecoverySlotFilename = "slot_recovery.age"

	// Argon2id hard safety bounds for interactive desktop unlock.
	// Lower bounds prevent weak key derivation; upper bounds prevent OOM or CPU DoS
	// when reading parameters from an untrusted or corrupted slot_password.bin file.
	MinArgon2Time      uint32 = 1
	MaxArgon2Time      uint32 = 16
	MinArgon2MemoryKiB uint32 = 16 * 1024  // 16 MiB
	MaxArgon2MemoryKiB uint32 = 512 * 1024 // 512 MiB
	MinArgon2Threads   uint8  = 1
	MaxArgon2Threads   uint8  = 16

	slot1Magic     = "EDDASLT1"
	slot1Version   = uint16(1)
	saltSize       = 32
	slot1HeaderLen = 8 + 2 + 4 + 4 + 1 + saltSize // 51 bytes
	kekSize        = chacha20poly1305.KeySize
)

// ErrSlotsAlreadyExist is returned when attempting to initialize slots in a directory
// that already contains slot_password.bin or slot_recovery.age.
var ErrSlotsAlreadyExist = errors.New("crypto: vault slots already exist in target directory")

// Argon2Params configures Argon2id key derivation for Slot 1.
type Argon2Params struct {
	Time      uint32
	MemoryKiB uint32
	Threads   uint8
}

// DefaultArgon2Params returns conservative interactive parameters (64 MiB, 3 iterations, 4 threads),
// targeting ~100-300 ms unlock time on typical desktop hardware without excessive RAM pressure.
func DefaultArgon2Params() Argon2Params {
	return Argon2Params{
		Time:      3,
		MemoryKiB: 64 * 1024,
		Threads:   4,
	}
}

// ValidateArgon2Params enforces both minimum security floors and maximum DoS/OOM caps.
func ValidateArgon2Params(p Argon2Params) error {
	if p.Time < MinArgon2Time || p.Time > MaxArgon2Time {
		return fmt.Errorf("crypto: argon2 time %d out of allowed range [%d, %d]", p.Time, MinArgon2Time, MaxArgon2Time)
	}
	if p.MemoryKiB < MinArgon2MemoryKiB || p.MemoryKiB > MaxArgon2MemoryKiB {
		return fmt.Errorf("crypto: argon2 memory %d KiB out of allowed range [%d, %d]", p.MemoryKiB, MinArgon2MemoryKiB, MaxArgon2MemoryKiB)
	}
	if p.Threads < MinArgon2Threads || p.Threads > MaxArgon2Threads {
		return fmt.Errorf("crypto: argon2 threads %d out of allowed range [%d, %d]", p.Threads, MinArgon2Threads, MaxArgon2Threads)
	}
	return nil
}

// VaultKeys holds the decrypted in-memory cryptographic material for an open vault.
// Call Zeroize when closing or locking the vault (best-effort in Go due to GC).
type VaultKeys struct {
	DEK           []byte
	AgePrivateKey string
	AgePublicKey  string
}

// Zeroize overwrites sensitive byte slices in memory (best-effort due to Go's garbage collector).
func (k *VaultKeys) Zeroize() {
	if k == nil {
		return
	}
	ZeroizeBytes(k.DEK)
	k.DEK = nil
	k.AgePrivateKey = ""
}

// ZeroizeBytes overwrites a byte slice with zeros (best-effort due to Go's garbage collector).
func ZeroizeBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

type slot1Payload struct {
	Version       uint16 `json:"v"`
	DEK           []byte `json:"dek"`
	AgePrivateKey string `json:"age_private_key"`
}

type slot2Payload struct {
	Version uint16 `json:"v"`
	DEK     []byte `json:"dek"`
}

type parsedSlot1 struct {
	params     Argon2Params
	aad        []byte
	salt       []byte
	nonce      []byte
	ciphertext []byte
}

// ValidateMasterPassword enforces the backend minimum master password policy.
// It is called on vault creation, password rotation, and backup restore (not on unlock).
func ValidateMasterPassword(password []byte) error {
	if len(bytes.TrimSpace(password)) == 0 {
		return errors.New("crypto: master password must not be empty")
	}
	if utf8.RuneCount(password) < MinMasterPasswordLength {
		return fmt.Errorf("crypto: master password must be at least %d characters", MinMasterPasswordLength)
	}
	return nil
}

// GenerateVaultKeys creates a fresh 64-byte DEK and age X25519 keypair in memory without touching disk.
func GenerateVaultKeys() (*VaultKeys, error) {
	dek := make([]byte, DEKSize)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, fmt.Errorf("crypto: generate DEK: %w", err)
	}

	identity, err := age.GenerateX25519Identity()
	if err != nil {
		ZeroizeBytes(dek)
		return nil, fmt.Errorf("crypto: generate age identity: %w", err)
	}

	return &VaultKeys{
		DEK:           dek,
		AgePrivateKey: identity.String(),
		AgePublicKey:  identity.Recipient().String(),
	}, nil
}

// GenerateDEKWithIdentity generates a fresh 64-byte DEK while preserving an existing
// age X25519 identity. Used during backup restore so the user's printed recovery key
// remains valid for all future backups of the restored vault.
func GenerateDEKWithIdentity(ageSecretKey string) (*VaultKeys, error) {
	identity, err := age.ParseX25519Identity(ageSecretKey)
	if err != nil {
		return nil, fmt.Errorf("crypto: parse age identity: %w", err)
	}

	dek := make([]byte, DEKSize)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, fmt.Errorf("crypto: generate DEK: %w", err)
	}

	return &VaultKeys{
		DEK:           dek,
		AgePrivateKey: identity.String(),
		AgePublicKey:  identity.Recipient().String(),
	}, nil
}

// InitVaultSlots generates a fresh 64-byte DEK and age X25519 keypair, writing
// Slot 1 (slot_password.bin) and Slot 2 (slot_recovery.age) into vaultDir.
// Returns ErrSlotsAlreadyExist if either slot file already exists in vaultDir.
func InitVaultSlots(vaultDir string, masterPassword []byte, params Argon2Params) (*VaultKeys, error) {
	if err := ValidateMasterPassword(masterPassword); err != nil {
		return nil, err
	}
	if err := ValidateArgon2Params(params); err != nil {
		return nil, err
	}

	keys, err := GenerateVaultKeys()
	if err != nil {
		return nil, err
	}
	if err := WriteVaultSlots(vaultDir, keys, masterPassword, params); err != nil {
		keys.Zeroize()
		return nil, err
	}
	return keys, nil
}

// WriteVaultSlots writes Slot 1 and Slot 2 for the supplied keys into vaultDir.
// It refuses to overwrite existing slots and cleans up Slot 1 if writing Slot 2 fails.
func WriteVaultSlots(vaultDir string, keys *VaultKeys, masterPassword []byte, params Argon2Params) error {
	if keys == nil || len(keys.DEK) != DEKSize || keys.AgePrivateKey == "" {
		return errors.New("crypto: valid vault keys required")
	}
	if err := ValidateMasterPassword(masterPassword); err != nil {
		return err
	}
	if err := ValidateArgon2Params(params); err != nil {
		return err
	}
	identity, err := age.ParseX25519Identity(keys.AgePrivateKey)
	if err != nil {
		return fmt.Errorf("crypto: parse age identity: %w", err)
	}
	if keys.AgePublicKey != "" && identity.Recipient().String() != keys.AgePublicKey {
		return errors.New("crypto: age public key does not match private key")
	}

	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		return fmt.Errorf("crypto: create vault dir: %w", err)
	}

	slot1Path := filepath.Join(vaultDir, PasswordSlotFilename)
	slot2Path := filepath.Join(vaultDir, RecoverySlotFilename)
	if fileExists(slot1Path) || fileExists(slot2Path) {
		return ErrSlotsAlreadyExist
	}

	if err := writeSlot1(slot1Path, masterPassword, params, keys); err != nil {
		return err
	}
	if err := writeSlot2(slot2Path, identity.Recipient(), keys.DEK); err != nil {
		_ = os.Remove(slot1Path)
		return err
	}
	return nil
}

// UnlockWithPassword decrypts Slot 1 using the master password and returns the DEK and age keys.
func UnlockWithPassword(vaultDir string, masterPassword []byte) (*VaultKeys, error) {
	if len(masterPassword) == 0 {
		return nil, errors.New("crypto: master password must not be empty")
	}

	raw, err := os.ReadFile(filepath.Join(vaultDir, PasswordSlotFilename))
	if err != nil {
		return nil, fmt.Errorf("crypto: read password slot: %w", err)
	}

	parsed, err := parseSlot1(raw)
	if err != nil {
		return nil, err
	}

	kek := argon2.IDKey(masterPassword, parsed.salt, parsed.params.Time, parsed.params.MemoryKiB, parsed.params.Threads, kekSize)
	defer ZeroizeBytes(kek)

	aead, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return nil, fmt.Errorf("crypto: init AEAD: %w", err)
	}

	plaintext, err := aead.Open(nil, parsed.nonce, parsed.ciphertext, parsed.aad)
	if err != nil {
		return nil, errors.New("crypto: invalid password or corrupted password slot")
	}
	defer ZeroizeBytes(plaintext)

	var payload slot1Payload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return nil, fmt.Errorf("crypto: decode password slot payload: %w", err)
	}
	if payload.Version != slot1Version || len(payload.DEK) != DEKSize {
		ZeroizeBytes(payload.DEK)
		return nil, errors.New("crypto: invalid password slot payload")
	}

	identity, err := age.ParseX25519Identity(payload.AgePrivateKey)
	if err != nil {
		ZeroizeBytes(payload.DEK)
		return nil, fmt.Errorf("crypto: parse stored age identity: %w", err)
	}

	return &VaultKeys{
		DEK:           payload.DEK,
		AgePrivateKey: identity.String(),
		AgePublicKey:  identity.Recipient().String(),
	}, nil
}

func parseSlot1(raw []byte) (*parsedSlot1, error) {
	const nonceLen = chacha20poly1305.NonceSizeX
	const minCiphertextLen = chacha20poly1305.Overhead + 1
	if len(raw) < slot1HeaderLen+nonceLen+minCiphertextLen {
		return nil, errors.New("crypto: password slot truncated")
	}
	if string(raw[:8]) != slot1Magic {
		return nil, errors.New("crypto: invalid password slot magic")
	}

	version := binary.BigEndian.Uint16(raw[8:10])
	if version != slot1Version {
		return nil, fmt.Errorf("crypto: unsupported password slot version %d", version)
	}
	params := Argon2Params{
		Time:      binary.BigEndian.Uint32(raw[10:14]),
		MemoryKiB: binary.BigEndian.Uint32(raw[14:18]),
		Threads:   raw[18],
	}
	if err := ValidateArgon2Params(params); err != nil {
		return nil, err
	}

	return &parsedSlot1{
		params:     params,
		aad:        raw[:slot1HeaderLen],
		salt:       raw[19:slot1HeaderLen],
		nonce:      raw[slot1HeaderLen : slot1HeaderLen+nonceLen],
		ciphertext: raw[slot1HeaderLen+nonceLen:],
	}, nil
}

// UnlockWithRecoveryKey decrypts Slot 2 using the printed age secret key (AGE-SECRET-KEY-1...).
func UnlockWithRecoveryKey(vaultDir string, ageSecretKey string) (*VaultKeys, error) {
	identity, err := age.ParseX25519Identity(ageSecretKey)
	if err != nil {
		return nil, fmt.Errorf("crypto: parse recovery key: %w", err)
	}

	f, err := os.Open(filepath.Join(vaultDir, RecoverySlotFilename))
	if err != nil {
		return nil, fmt.Errorf("crypto: open recovery slot: %w", err)
	}
	defer f.Close()

	decReader, err := age.Decrypt(f, identity)
	if err != nil {
		return nil, errors.New("crypto: recovery key failed to decrypt recovery slot")
	}
	plaintext, err := io.ReadAll(decReader)
	if err != nil {
		return nil, fmt.Errorf("crypto: read decrypted recovery slot: %w", err)
	}
	defer ZeroizeBytes(plaintext)

	var payload slot2Payload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return nil, fmt.Errorf("crypto: decode recovery slot payload: %w", err)
	}
	if payload.Version != slot1Version || len(payload.DEK) != DEKSize {
		ZeroizeBytes(payload.DEK)
		return nil, errors.New("crypto: invalid recovery slot payload")
	}

	return &VaultKeys{
		DEK:           payload.DEK,
		AgePrivateKey: identity.String(),
		AgePublicKey:  identity.Recipient().String(),
	}, nil
}

// VerifyVaultKeys validates that keys are internally consistent and match the vault's
// Slot 2 (slot_recovery.age) in vaultDir.
func VerifyVaultKeys(vaultDir string, keys *VaultKeys) error {
	if keys == nil || len(keys.DEK) != DEKSize || keys.AgePrivateKey == "" || keys.AgePublicKey == "" {
		return errors.New("crypto: valid unlocked vault keys required")
	}
	identity, err := age.ParseX25519Identity(keys.AgePrivateKey)
	if err != nil {
		return fmt.Errorf("crypto: parse vault age identity: %w", err)
	}
	if identity.Recipient().String() != keys.AgePublicKey {
		return errors.New("crypto: vault age public key does not match private key")
	}

	recovered, err := UnlockWithRecoveryKey(vaultDir, keys.AgePrivateKey)
	if err != nil {
		return fmt.Errorf("crypto: verify keys against recovery slot: %w", err)
	}
	defer recovered.Zeroize()

	if subtle.ConstantTimeCompare(recovered.DEK, keys.DEK) != 1 {
		return errors.New("crypto: vault keys DEK does not match recovery slot")
	}
	return nil
}

// ChangeMasterPassword re-encrypts Slot 1 with a new password without touching vault.db or Slot 2.
// It verifies that keys belong to vaultDir before overwriting Slot 1.
func ChangeMasterPassword(vaultDir string, keys *VaultKeys, newPassword []byte, params Argon2Params) error {
	if err := ValidateMasterPassword(newPassword); err != nil {
		return err
	}
	if err := ValidateArgon2Params(params); err != nil {
		return err
	}
	if err := VerifyVaultKeys(vaultDir, keys); err != nil {
		return err
	}
	return writeSlot1(filepath.Join(vaultDir, PasswordSlotFilename), newPassword, params, keys)
}

func writeSlot1(path string, password []byte, params Argon2Params, keys *VaultKeys) error {
	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return fmt.Errorf("crypto: generate salt: %w", err)
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return fmt.Errorf("crypto: generate nonce: %w", err)
	}

	header := make([]byte, 0, slot1HeaderLen)
	header = append(header, []byte(slot1Magic)...)
	header = binary.BigEndian.AppendUint16(header, slot1Version)
	header = binary.BigEndian.AppendUint32(header, params.Time)
	header = binary.BigEndian.AppendUint32(header, params.MemoryKiB)
	header = append(header, params.Threads)
	header = append(header, salt...)

	payloadBytes, err := json.Marshal(slot1Payload{
		Version:       slot1Version,
		DEK:           keys.DEK,
		AgePrivateKey: keys.AgePrivateKey,
	})
	if err != nil {
		return fmt.Errorf("crypto: encode password slot payload: %w", err)
	}
	defer ZeroizeBytes(payloadBytes)

	kek := argon2.IDKey(password, salt, params.Time, params.MemoryKiB, params.Threads, kekSize)
	defer ZeroizeBytes(kek)

	aead, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return fmt.Errorf("crypto: init AEAD: %w", err)
	}

	ciphertext := aead.Seal(nil, nonce, payloadBytes, header)
	out := make([]byte, 0, len(header)+len(nonce)+len(ciphertext))
	out = append(out, header...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)

	if err := AtomicWriteFile(path, out, 0o600); err != nil {
		return fmt.Errorf("crypto: write password slot: %w", err)
	}
	return nil
}

func writeSlot2(path string, recipient age.Recipient, dek []byte) error {
	payloadBytes, err := json.Marshal(slot2Payload{
		Version: slot1Version,
		DEK:     dek,
	})
	if err != nil {
		return fmt.Errorf("crypto: encode recovery slot payload: %w", err)
	}
	defer ZeroizeBytes(payloadBytes)

	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, recipient)
	if err != nil {
		return fmt.Errorf("crypto: init age encryptor: %w", err)
	}
	if _, err := w.Write(payloadBytes); err != nil {
		return fmt.Errorf("crypto: encrypt recovery slot: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("crypto: finalize recovery slot: %w", err)
	}

	if err := AtomicWriteFile(path, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("crypto: write recovery slot: %w", err)
	}
	return nil
}

// AtomicWriteFile writes data to a unique per-operation temporary file in the target directory,
// fsyncs, closes (required on Windows), atomically renames into place, and performs a
// best-effort directory fsync.
func AtomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("atomic write: create tmp: %w", err)
	}
	tmpPath := f.Name()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if perm != 0 {
		if err := f.Chmod(perm); err != nil {
			_ = f.Close()
			return fmt.Errorf("atomic write: chmod tmp: %w", err)
		}
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("atomic write: write tmp: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("atomic write: sync tmp: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("atomic write: close tmp: %w", err)
	}

	if err := RenameFile(tmpPath, path); err != nil {
		return fmt.Errorf("atomic write: rename: %w", err)
	}
	cleanup = false

	SyncDirBestEffort(dir)
	return nil
}

// SyncFile opens path for read-write (required by FlushFileBuffers on Windows) and calls Sync.
func SyncFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("sync file: open: %w", err)
	}
	syncErr := f.Sync()
	closeErr := f.Close()
	if syncErr != nil {
		return fmt.Errorf("sync file: sync: %w", syncErr)
	}
	if closeErr != nil {
		return fmt.Errorf("sync file: close: %w", closeErr)
	}
	return nil
}

// SyncDirBestEffort flushes directory metadata where supported by the OS.
func SyncDirBestEffort(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	// On Windows, Sync on a directory handle is unsupported and returns an error; ignore safely.
	_ = d.Sync()
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
