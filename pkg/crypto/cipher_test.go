package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"strings"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := "app-secret-for-test"
	plain := "74rGAtDoaJzzA09Q"
	ct, err := Encrypt(plain, key)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ct, plain) {
		t.Fatal("密文里不该出现明文")
	}
	got, err := Decrypt(ct, key)
	if err != nil {
		t.Fatal(err)
	}
	if got != plain {
		t.Fatalf("往返不一致: %q != %q", got, plain)
	}
}

func TestEncryptUsesRandomNonce(t *testing.T) {

	a, _ := Encrypt("same", "k")
	b, _ := Encrypt("same", "k")
	if a == b {
		t.Fatal("两次加密结果相同，nonce 没有随机化")
	}
}

func TestDecryptRejectsWrongKeyAndTamperedText(t *testing.T) {
	ct, _ := Encrypt("secret", "key-a")
	if _, err := Decrypt(ct, "key-b"); err == nil {
		t.Fatal("换个密钥应当解不开")
	}

	tampered := []byte(ct)
	if tampered[len(tampered)/2] == 'A' {
		tampered[len(tampered)/2] = 'B'
	} else {
		tampered[len(tampered)/2] = 'A'
	}
	if _, err := Decrypt(string(tampered), "key-a"); err == nil {
		t.Fatal("被改动的密文必须解密失败（认证加密的意义）")
	}
}

func TestCipherRejectsEmptyKey(t *testing.T) {
	if _, err := Encrypt("x", ""); err == nil {
		t.Fatal("空密钥应当报错")
	}
	if _, err := Decrypt("x", ""); err == nil {
		t.Fatal("空密钥应当报错")
	}
	if _, err := EncryptWithContext("x", "", "p", nil); err == nil {
		t.Fatal("空密钥应当报错")
	}
	if _, err := DecryptWithContext("v2:xxx", "", "p", nil); err == nil {
		t.Fatal("空密钥应当报错")
	}
}

func TestEncryptV2FormatAndLegacyV1Decrypt(t *testing.T) {
	key := "app-secret-for-test"
	plain := "legacy-and-v2-secret"

	ct, err := Encrypt(plain, key)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ct, cipherV2Prefix) {
		t.Fatalf("Encrypt 应产出 v2: 前缀密文，实际 %q", ct)
	}
	got, err := Decrypt(ct, key)
	if err != nil || got != plain {
		t.Fatalf("v2 往返失败: got=%q err=%v", got, err)
	}

	// 构造存量 v1（单次 SHA-256、无前缀、无 AAD）密文，验证 Decrypt 兼容解密。
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		t.Fatal(err)
	}
	legacy := base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil))
	gotLegacy, err := Decrypt(legacy, key)
	if err != nil || gotLegacy != plain {
		t.Fatalf("兼容解密 v1 失败: got=%q err=%v", gotLegacy, err)
	}
	if _, err := DecryptWithContext(legacy, key, defaultCipherPurpose, nil); err == nil {
		t.Fatal("DecryptWithContext 不应降级解密 v1 密文")
	}
}

func TestEncryptDecryptWithContextAADAndPurpose(t *testing.T) {
	ct, err := EncryptWithContext("token-123", "master-key", "module:webhook", []byte("row-1"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecryptWithContext(ct, "master-key", "module:webhook", []byte("row-1"))
	if err != nil || got != "token-123" {
		t.Fatalf("正常解密失败: got=%q err=%v", got, err)
	}
	if _, err := DecryptWithContext(ct, "master-key", "module:ai", []byte("row-1")); err == nil {
		t.Fatal("跨 purpose 解密必须失败")
	}
	if _, err := DecryptWithContext(ct, "master-key", "module:webhook", []byte("row-2")); err == nil {
		t.Fatal("跨 AAD 解密必须失败")
	}
	if _, err := Decrypt(ct, "master-key"); err == nil {
		t.Fatal("默认 Decrypt 不得解开带专属 purpose/AAD 的密文")
	}
}
