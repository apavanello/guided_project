package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/pbkdf2"
)

const (
	encPrefix  = "ENC:"
	keyLen     = 32
	saltLen    = 16
	iterations = 100000
)

// DeriveKey generates a 32-byte AES key from hostname + username using PBKDF2.
func DeriveKey() ([]byte, error) {
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unknown-host"
	}

	username := os.Getenv("USERNAME")
	if username == "" {
		username = os.Getenv("USER")
	}
	if username == "" {
		username = "unknown-user"
	}

	seed := fmt.Sprintf("%s:%s:guided-project", hostname, username)
	salt := sha256.Sum256([]byte(seed))

	key := pbkdf2.Key([]byte(seed), salt[:saltLen], iterations, keyLen, sha256.New)
	return key, nil
}

// Encrypt encrypts plaintext using AES-256-GCM and returns "ENC:<base64>" string.
func Encrypt(key []byte, plaintext string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("creating cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("creating GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generating nonce: %w", err)
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	encoded := base64.StdEncoding.EncodeToString(ciphertext)

	return encPrefix + encoded, nil
}

// Decrypt decrypts an "ENC:<base64>" string using AES-256-GCM.
func Decrypt(key []byte, encrypted string) (string, error) {
	if !IsEncrypted(encrypted) {
		return encrypted, nil
	}

	encoded := strings.TrimPrefix(encrypted, encPrefix)
	ciphertext, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decoding base64: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("creating cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("creating GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypting: %w (key may have changed - reconfigure API key)", err)
	}

	return string(plaintext), nil
}

// IsEncrypted checks if a string is in the "ENC:<base64>" format.
func IsEncrypted(s string) bool {
	return strings.HasPrefix(s, encPrefix)
}

// MaskKey returns a masked version of an API key, showing only last 4 chars.
func MaskKey(key string) string {
	if len(key) <= 4 {
		return "****"
	}
	return "***" + key[len(key)-4:]
}
