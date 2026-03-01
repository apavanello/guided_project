package crypto

import (
	"testing"
)

func TestEncryptDecrypt(t *testing.T) {
	key, err := DeriveKey()
	if err != nil {
		t.Fatalf("DeriveKey() error: %v", err)
	}

	plaintext := "sk-or-v1-abc123def456"

	encrypted, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt() error: %v", err)
	}

	if !IsEncrypted(encrypted) {
		t.Errorf("Encrypt() should return ENC: prefixed string, got %q", encrypted)
	}

	decrypted, err := Decrypt(key, encrypted)
	if err != nil {
		t.Fatalf("Decrypt() error: %v", err)
	}

	if decrypted != plaintext {
		t.Errorf("Decrypt() = %q, want %q", decrypted, plaintext)
	}
}

func TestDecryptWrongKey(t *testing.T) {
	key, _ := DeriveKey()
	encrypted, _ := Encrypt(key, "secret-value")

	wrongKey := make([]byte, 32)
	copy(wrongKey, "wrong-key-material-for-testing!!")

	_, err := Decrypt(wrongKey, encrypted)
	if err == nil {
		t.Error("Decrypt() with wrong key should return error")
	}
}

func TestDecryptPlaintext(t *testing.T) {
	key, _ := DeriveKey()
	result, err := Decrypt(key, "not-encrypted")
	if err != nil {
		t.Fatalf("Decrypt() on plaintext should not error: %v", err)
	}
	if result != "not-encrypted" {
		t.Errorf("Decrypt() on plaintext = %q, want %q", result, "not-encrypted")
	}
}

func TestMaskKey(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"sk-or-v1-abc123def456", "***f456"},
		{"abc", "****"},
		{"", "****"},
		{"abcd", "****"},
		{"abcde", "***bcde"},
	}

	for _, tt := range tests {
		got := MaskKey(tt.input)
		if got != tt.want {
			t.Errorf("MaskKey(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestIsEncrypted(t *testing.T) {
	if !IsEncrypted("ENC:abc123") {
		t.Error("IsEncrypted(\"ENC:abc123\") should be true")
	}
	if IsEncrypted("plaintext") {
		t.Error("IsEncrypted(\"plaintext\") should be false")
	}
}
