package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
)

// DevFallbackKey is used only when DATA_ENCRYPTION_KEY is unset outside production; production start-up rejects it.
const DevFallbackKey = "12345678901234567890123456789012"

// EncryptionKey is 32 bytes for AES-256. Set DATA_ENCRYPTION_KEY (exactly 32 bytes) outside local development;
// the built-in fallback exists only so a fresh checkout runs.
var EncryptionKey = loadKey()

func loadKey() []byte {
	if k := os.Getenv("DATA_ENCRYPTION_KEY"); len(k) == 32 {
		return []byte(k)
	}
	return []byte(DevFallbackKey)
}

// Hash is a keyed digest for equality lookups on encrypted values (for example a unique NIK).
func Hash(value string) string {
	sum := sha256.Sum256(append(append([]byte{}, EncryptionKey...), []byte(value)...))
	return hex.EncodeToString(sum[:])
}

// Reveal returns the plaintext of a stored secret, accepting legacy plaintext rows.
func Reveal(stored string) string {
	if stored == "" {
		return ""
	}
	if plain, err := Decrypt(stored); err == nil && plain != "" {
		return plain
	}
	return stored
}

// Encrypt encrypts a plaintext string into a hex-encoded AES-GCM ciphertext
func Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}

	block, err := aes.NewCipher(EncryptionKey)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return hex.EncodeToString(ciphertext), nil
}

// Decrypt decrypts a hex-encoded AES-GCM ciphertext into plaintext
func Decrypt(ciphertextHex string) (string, error) {
	if ciphertextHex == "" {
		return "", nil
	}

	data, err := hex.DecodeString(ciphertextHex)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(EncryptionKey)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("malformed ciphertext")
	}

	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

// minCiphertextHex is nonce (12) + GCM tag (16) bytes in hex; any value Encrypt produced is at least this long.
const minCiphertextHex = (12 + 16) * 2

// LooksEncrypted reports whether a stored value has the shape Encrypt produces (even-length hex, at least nonce+tag).
// It is a format check, so it also recognises values sealed with a different key; use Decrypt to prove the key matches.
func LooksEncrypted(stored string) bool {
	if len(stored) < minCiphertextHex || len(stored)%2 != 0 {
		return false
	}
	_, err := hex.DecodeString(stored)
	return err == nil
}
