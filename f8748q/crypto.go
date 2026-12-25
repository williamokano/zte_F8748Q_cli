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

// formKey is a one-time key for the encrypted values of one form.
type formKey struct{ key, iv string }

func newFormKey() (formKey, error) {
	key, err := randomDigits(16)
	if err != nil {
		return formKey{}, err
	}
	iv, err := randomDigits(16)
	return formKey{key, iv}, err
}

// encrypt encrypts a form value. Like the router's page, it leaves an empty one
// as it is.
func (k formKey) encrypt(plain string) (string, error) {
	block, iv, err := secretCipher(k.key, k.iv)
	if err != nil {
		return "", err
	}
	data := []byte(plain)
	if rest := len(data) % aes.BlockSize; rest != 0 {
		data = append(data, make([]byte, aes.BlockSize-rest)...)
	}
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(data, data)
	return base64.StdEncoding.EncodeToString(data), nil
}

// field returns the key itself, encrypted for the router. It goes at the end of
// the form.
func (k formKey) field(router *rsa.PublicKey) (field, error) {
	value, err := encryptRSA(router, k.key+"+"+k.iv)
	return field{"encode", value}, err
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
