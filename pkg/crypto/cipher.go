package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"strings"
)

var (
	ErrCipherKeyMissing  = errors.New("加密密钥未配置")
	ErrCipherInvalidData = errors.New("密文格式或长度非法")
)

const (
	cipherV2Prefix       = "v2:"
	cipherV2SaltSize     = 32
	cipherV2KeySize      = 32
	defaultCipherPurpose = "go_wp/default-v2"
)

func deriveLegacyKey(key string) ([]byte, error) {
	if key == "" {
		return nil, ErrCipherKeyMissing
	}
	sum := sha256.Sum256([]byte(key))
	return sum[:], nil
}

func deriveHKDFKey(key string, salt []byte, purpose string) ([]byte, error) {
	if key == "" {
		return nil, ErrCipherKeyMissing
	}
	return hkdf.Key(sha256.New, []byte(key), salt, purpose, cipherV2KeySize)
}

func buildContextAAD(purpose string, aad []byte) []byte {
	out := make([]byte, 0, 8+len(purpose)+len(aad))
	out = binary.BigEndian.AppendUint32(out, uint32(len(purpose)))
	out = append(out, purpose...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(aad)))
	out = append(out, aad...)
	return out
}

// Encrypt 使用 v2 格式（32 字节随机盐 + HKDF-SHA256 + AES-256-GCM）加密明文。
//
// 需要按模块/字段做严格域分离与 AAD 绑定时，请使用 EncryptWithContext。
func Encrypt(plaintext, key string) (string, error) {
	return EncryptWithContext(plaintext, key, defaultCipherPurpose, nil)
}

// EncryptWithContext 使用 HKDF-SHA256（随机盐 + purpose 域分离）与长度前缀编码的 AAD 加密明文。
func EncryptWithContext(plaintext, key, purpose string, aad []byte) (string, error) {
	if key == "" {
		return "", ErrCipherKeyMissing
	}
	if purpose == "" {
		purpose = defaultCipherPurpose
	}
	salt := make([]byte, cipherV2SaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", err
	}
	k, err := deriveHKDFKey(key, salt, purpose)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(k)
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
	raw := make([]byte, 0, cipherV2SaltSize+len(nonce)+len(plaintext)+gcm.Overhead())
	raw = append(raw, salt...)
	raw = append(raw, nonce...)
	raw = gcm.Seal(raw, nonce, []byte(plaintext), buildContextAAD(purpose, aad))
	return cipherV2Prefix + base64.StdEncoding.EncodeToString(raw), nil
}

// Decrypt 解密 v2 密文，并兼容存量无前缀 v1（单次 SHA-256）密文。
func Decrypt(ciphertext, key string) (string, error) {
	if key == "" {
		return "", ErrCipherKeyMissing
	}
	if strings.HasPrefix(ciphertext, cipherV2Prefix) {
		return DecryptWithContext(ciphertext, key, defaultCipherPurpose, nil)
	}
	return decryptLegacy(ciphertext, key)
}

// DecryptWithContext 严格解密 v2 密文并校验 purpose 与 aad 完全匹配，不降级到 v1。
func DecryptWithContext(ciphertext, key, purpose string, aad []byte) (string, error) {
	if key == "" {
		return "", ErrCipherKeyMissing
	}
	if !strings.HasPrefix(ciphertext, cipherV2Prefix) {
		return "", ErrCipherInvalidData
	}
	if purpose == "" {
		purpose = defaultCipherPurpose
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, cipherV2Prefix))
	if err != nil {
		return "", err
	}
	if len(raw) < cipherV2SaltSize {
		return "", errors.New("密文长度不足")
	}
	salt := raw[:cipherV2SaltSize]
	rest := raw[cipherV2SaltSize:]
	k, err := deriveHKDFKey(key, salt, purpose)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(rest) < gcm.NonceSize() {
		return "", errors.New("密文长度不足")
	}
	nonce, data := rest[:gcm.NonceSize()], rest[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, buildContextAAD(purpose, aad))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func decryptLegacy(ciphertext, key string) (string, error) {
	k, err := deriveLegacyKey(key)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("密文长度不足")
	}
	nonce, data := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
