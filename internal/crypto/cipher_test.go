package crypto

import (
	"encoding/base64"
	"testing"
)

func TestCipherEncryptDecrypt(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	c, err := NewCipher(key)
	if err != nil {
		t.Fatalf("NewCipher gagal: %v", err)
	}

	secret := "oauth-access-token-rahasia-123"
	enc, err := c.Encrypt(secret)
	if err != nil {
		t.Fatalf("Encrypt gagal: %v", err)
	}
	if string(enc) == secret {
		t.Fatalf("ciphertext tidak boleh sama dengan plaintext")
	}

	plain, err := c.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt gagal: %v", err)
	}
	if plain != secret {
		t.Fatalf("hasil dekripsi tidak cocok: dapat %q, harap %q", plain, secret)
	}
}

func TestNewCipherRejectsInvalidKey(t *testing.T) {
	if _, err := NewCipher("short-key"); err == nil {
		t.Fatalf("seharusnya gagal untuk key < 32 byte")
	}
}
