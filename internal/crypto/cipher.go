package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
)

type Cipher struct {
	aead cipher.AEAD
}

func NewCipher(base64Key string) (*Cipher, error) {
	raw, err := base64.StdEncoding.DecodeString(base64Key)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("master key harus 32 byte dalam format base64")
	}
	return newCipherFromBytes(raw)
}

// NewDevCipher menghasilkan cipher deterministik untuk mode development lokal
// ketika ZLFTR_MASTER_KEY belum diisi. Jangan digunakan di produksi.
func NewDevCipher() *Cipher {
	sum := sha256.Sum256([]byte("zlftr-dev-ephemeral-key-do-not-use-in-prod"))
	c, _ := newCipherFromBytes(sum[:])
	return c
}

func newCipherFromBytes(raw []byte) (*Cipher, error) {
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

func (c *Cipher) Encrypt(plaintext string) ([]byte, error) {
	if c == nil {
		return nil, errors.New("cipher belum diinisialisasi")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return c.aead.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

func (c *Cipher) Decrypt(ciphertext []byte) (string, error) {
	if c == nil {
		return "", errors.New("cipher belum diinisialisasi")
	}
	ns := c.aead.NonceSize()
	if len(ciphertext) < ns {
		return "", errors.New("ciphertext terlalu pendek")
	}
	nonce, body := ciphertext[:ns], ciphertext[ns:]
	plain, err := c.aead.Open(nil, nonce, body, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
