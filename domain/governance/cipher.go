package governance

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

// AESGCMCipher encrypts/decrypts organization secrets using AES-256-GCM (ARCHITECTURE.md §7.1).
type AESGCMCipher struct {
	keyVersion int
	key        [32]byte
}

var _ SecretCipher = (*AESGCMCipher)(nil)

func NewAESGCMCipher(masterKey string, keyVersion int) (*AESGCMCipher, error) {
	if masterKey == "" {
		return nil, errors.New("governance: empty master key for secret cipher")
	}
	if keyVersion <= 0 {
		keyVersion = 1
	}
	return &AESGCMCipher{
		keyVersion: keyVersion,
		key:        sha256.Sum256([]byte("mosaic:secret:v1:" + masterKey)),
	}, nil
}

func (c *AESGCMCipher) Encrypt(plaintext string) (string, string, int, error) {
	block, err := aes.NewCipher(c.key[:])
	if err != nil {
		return "", "", 0, fmt.Errorf("create aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", 0, fmt.Errorf("create gcm: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", "", 0, fmt.Errorf("generate nonce: %w", err)
	}

	ct := gcm.Seal(nil, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ct), base64.StdEncoding.EncodeToString(nonce), c.keyVersion, nil
}

func (c *AESGCMCipher) Decrypt(ciphertextB64 string, nonceB64 string, keyVersion int) (string, error) {
	if keyVersion != c.keyVersion {
		return "", fmt.Errorf("unsupported secret key_version %d", keyVersion)
	}
	ct, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	nonce, err := base64.StdEncoding.DecodeString(nonceB64)
	if err != nil {
		return "", fmt.Errorf("decode nonce: %w", err)
	}
	block, err := aes.NewCipher(c.key[:])
	if err != nil {
		return "", fmt.Errorf("create aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create gcm: %w", err)
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}
	return string(plain), nil
}
