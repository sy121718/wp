package feature

import (
	"context"
	"errors"
	"strings"
	"testing"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/public/test/support"
)

// TestSeoProviderCredentialsSaveEncrypted 走真实 PG：
// 凭据只落密文，空密钥拒绝保存，留空密钥字段保留旧值。
func TestSeoProviderCredentialsSaveEncrypted(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := seoservice.NewService(db, "test-cipher-secret", nil)
	ctx := context.Background()

	if err := svc.SaveGoogleClient(ctx, &seodto.GoogleClientReq{
		ClientID: "google-client", ClientSecret: "google-secret",
	}); err != nil {
		t.Fatalf("保存 Google 凭据失败: %v", err)
	}

	var row struct {
		Provider             string
		Status               string
		CredentialCiphertext string
	}
	if err := db.Table("seo_provider_connections").
		Select("provider, status, credential_ciphertext").
		Where("provider = ?", seoenums.ProviderGoogle).
		Take(&row).Error; err != nil {
		t.Fatalf("读连接失败: %v", err)
	}
	if row.Status != seoenums.StatusConfigured {
		t.Fatalf("连接状态应为 configured，实际 %q", row.Status)
	}
	if strings.Contains(row.CredentialCiphertext, "google-secret") {
		t.Fatal("凭据列出现了明文")
	}

	settings, err := svc.GoogleSettings(ctx, "", true)
	if err != nil {
		t.Fatalf("读取设置失败: %v", err)
	}
	if settings.ClientID != "google-client" || !settings.HasSecret || !settings.Configured {
		t.Fatalf("设置回显不正确: %+v", settings)
	}

	// 密钥留空：保留旧密文，只更新 client_id。
	if err := svc.SaveGoogleClient(ctx, &seodto.GoogleClientReq{ClientID: "google-client-2"}); err != nil {
		t.Fatalf("留空密钥保存失败: %v", err)
	}
	settings, err = svc.GoogleSettings(ctx, "", true)
	if err != nil {
		t.Fatalf("读取设置失败: %v", err)
	}
	if !settings.HasSecret || settings.ClientID != "google-client-2" {
		t.Fatalf("留空密钥应保留已存密文: %+v", settings)
	}

	noCipher := seoservice.NewService(db, "", nil)
	err = noCipher.SaveDataForSEO(ctx, &seodto.DataForSEOReq{Login: "login", Password: "password"})
	if !errors.Is(err, seoenums.Err(seoenums.ErrNoCipher)) {
		t.Fatalf("空加密密钥应返回 ErrNoCipher，实际 %v", err)
	}
}
