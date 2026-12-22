//go:build !windows

package session

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// Off Windows there is no DPAPI. The session record is encrypted with
// AES-GCM under a random key kept in a owner-only file (0600) beside the
// app's other settings, so neither the cookie nor the account name is
// written in plain text and other local users cannot read it.

const sealedMagic = "MRW1"

func keyPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return "", errors.New("no config directory for the session key")
	}
	return filepath.Join(dir, "PoE2Filtre", "session.key"), nil
}

func loadKey() ([]byte, error) {
	path, err := keyPath()
	if err != nil {
		return nil, err
	}
	if raw, err := os.ReadFile(path); err == nil && len(raw) == 32 {
		return raw, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	// If another instance raced us, use the key it wrote.
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return key, nil
}

func protect(plain []byte) ([]byte, error) {
	key, err := loadKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(sealedMagic)+len(nonce)+len(plain)+gcm.Overhead())
	out = append(out, sealedMagic...)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plain, nil)
	return out, nil
}

func unprotect(sealed []byte) ([]byte, error) {
	// Files written before encryption (or from Windows) pass through as-is.
	if len(sealed) < len(sealedMagic)+12 || string(sealed[:len(sealedMagic)]) != sealedMagic {
		return append([]byte(nil), sealed...), nil
	}
	key, err := loadKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	body := sealed[len(sealedMagic):]
	if len(body) < gcm.NonceSize() {
		return nil, errors.New("session record is truncated")
	}
	nonce, ciphertext := body[:gcm.NonceSize()], body[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ciphertext, nil)
}
