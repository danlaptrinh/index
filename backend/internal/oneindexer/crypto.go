package oneindexer

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

type savedCredentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func deriveAESKey(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func EncryptCredentials(secret, email, password string) (string, error) {
	raw, err := json.Marshal(savedCredentials{
		Email:    strings.TrimSpace(email),
		Password: password,
	})
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(deriveAESKey(secret))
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

	sealed := gcm.Seal(nonce, nonce, raw, nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func DecryptCredentials(secret, encoded string) (string, string, error) {
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", "", err
	}

	block, err := aes.NewCipher(deriveAESKey(secret))
	if err != nil {
		return "", "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}

	ns := gcm.NonceSize()
	if len(data) < ns {
		return "", "", errors.New("invalid encrypted credentials")
	}

	plain, err := gcm.Open(nil, data[:ns], data[ns:], nil)
	if err != nil {
		return "", "", err
	}

	var creds savedCredentials
	if err := json.Unmarshal(plain, &creds); err != nil {
		return "", "", err
	}
	return strings.TrimSpace(creds.Email), creds.Password, nil
}
