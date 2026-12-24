package f8748q

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
)

var publicKeyPattern = regexp.MustCompile(`(?s)-----BEGIN PUBLIC KEY-----.+?-----END PUBLIC KEY-----`)

func findPublicKey(page string) (*rsa.PublicKey, error) {
	// Inside the page's script, line breaks are written as \n.
	text := strings.ReplaceAll(publicKeyPattern.FindString(page), `\n`, "\n")
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, errors.New("no signing key in the router's login page")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("signing key: %w", err)
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("signing key is not RSA")
	}
	return key, nil
}

func encryptRSA(key *rsa.PublicKey, text string) (string, error) {
	// PKCS #1 v1.5 is what the router expects.
	out, err := rsa.EncryptPKCS1v15(rand.Reader, key, []byte(text))
	return base64.StdEncoding.EncodeToString(out), err
}

// secretCipher returns the AES block and IV derived from a key and IV phrase.
func secretCipher(key, iv string) (cipher.Block, []byte, error) {
	k, v := sha256.Sum256([]byte(key)), sha256.Sum256([]byte(iv))
	block, err := aes.NewCipher(k[:])
	return block, v[:aes.BlockSize], err
}

// encryptSecret encrypts a form value with a one-time key. The second result
// is that key, encrypted for the router, to send as the "encode" field.
func encryptSecret(router *rsa.PublicKey, plain string) (value, encode string, err error) {
	key, err := randomDigits(16)
	if err != nil {
		return "", "", err
	}
	iv, err := randomDigits(16)
	if err != nil {
		return "", "", err
	}
	block, ivBytes, err := secretCipher(key, iv)
	if err != nil {
		return "", "", err
	}
	data := []byte(plain)
	if rest := len(data) % aes.BlockSize; rest != 0 {
		data = append(data, make([]byte, aes.BlockSize-rest)...)
	}
	cipher.NewCBCEncrypter(block, ivBytes).CryptBlocks(data, data)
	encode, err = encryptRSA(router, key+"+"+iv)
	return base64.StdEncoding.EncodeToString(data), encode, err
}

// decryptSecret decrypts a value the router encrypted with the page's token.
func decryptSecret(value, token string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(data)%aes.BlockSize != 0 {
		return "", errors.New("could not decrypt a value from the router")
	}
	reversed := []byte(token)
	slices.Reverse(reversed)
	block, iv, err := secretCipher(token, string(reversed))
	if err != nil {
		return "", err
	}
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(data, data)
	return string(bytes.TrimRight(data, "\x00")), nil
}

func randomDigits(n int) (string, error) {
	digits := make([]byte, n)
	for i := range digits {
		d, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		digits[i] = '0' + byte(d.Int64())
	}
	return string(digits), nil
}
