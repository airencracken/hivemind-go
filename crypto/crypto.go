package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

var (
	ErrDecrypt = errors.New("decryption failed")
)

func Encrypt(plaintext, password string) (string, error) {
	key := sha256.Sum256([]byte(password))

	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", fmt.Errorf("aes new cipher: %w", err)
	}

	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return "", fmt.Errorf("rand read: %w", err)
	}

	cbc := cipher.NewCBCEncrypter(block, iv)

	padded := pkcs7Pad([]byte(plaintext), aes.BlockSize)
	out := make([]byte, len(padded))
	cbc.CryptBlocks(out, padded)

	result := append(iv, out...)
	return base64.StdEncoding.EncodeToString(result), nil
}

func Decrypt(encoded, password string) (string, error) {
	key := sha256.Sum256([]byte(password))

	ciphertext, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("base64 decode: %w", err)
	}

	if len(ciphertext) < aes.BlockSize {
		return "", ErrDecrypt
	}

	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", fmt.Errorf("aes new cipher: %w", err)
	}

	iv := ciphertext[:aes.BlockSize]
	ciphertext = ciphertext[aes.BlockSize:]

	if len(ciphertext)%aes.BlockSize != 0 {
		return "", ErrDecrypt
	}

	cbc := cipher.NewCBCDecrypter(block, iv)
	out := make([]byte, len(ciphertext))
	cbc.CryptBlocks(out, ciphertext)

	unpadded, err := pkcs7Unpad(out)
	if err != nil {
		return "", ErrDecrypt
	}

	return string(unpadded), nil
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	padLen := blockSize - len(data)%blockSize
	pad := make([]byte, padLen)
	for i := range pad {
		pad[i] = byte(padLen)
	}
	return append(data, pad...)
}

func pkcs7Unpad(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty data")
	}
	padLen := int(data[len(data)-1])
	if padLen > len(data) || padLen > aes.BlockSize {
		return nil, errors.New("invalid padding")
	}
	for i := len(data) - padLen; i < len(data); i++ {
		if data[i] != byte(padLen) {
			return nil, errors.New("invalid padding")
		}
	}
	return data[:len(data)-padLen], nil
}
