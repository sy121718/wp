package sysconfigservice_test

import (
	"context"
	"strings"
	"testing"
	"time"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigmodel "go_wp/internal/module/sysconfig/model"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

func TestSysConfigCDNEncryptAuditRedactionAndEffectiveFallback(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	svc := sysconfigservice.NewServiceWithSecret(db, nil, "test-secret-key-for-aes-gcm-32bytes!")
	svc.InvalidateCDN()
	t.Cleanup(svc.InvalidateCDN)

	// 1. 解析多行 zone_map（忽略注释与空行，拒绝格式错误）。
	zm, normText, err := sysconfigservice.ParseCDNZoneMap("# comment\n Shop.Example.com = z1 \n\neu.example.org=z2\n")
	if err != nil || len(zm) != 2 || zm["shop.example.com"] != "z1" || zm["eu.example.org"] != "z2" || !strings.Contains(normText, "shop.example.com=z1") {
		t.Fatalf("ParseCDNZoneMap 异常: zm=%+v text=%q err=%v", zm, normText, err)
	}
	if _, _, err := sysconfigservice.ParseCDNZoneMap("broken-line"); err == nil {
		t.Fatal("非法 zone_map 行应报错")
	}

	// 2. 尚未保存过后台 CDN 设置时，ResolveEffectiveCDN 应回退启动期配置。
	fallbackCF := publish.CloudflareConfig{
		Enabled:  true,
		APIToken: "env-tok",
		ZoneID:   "env-zone",
		Scheme:   "https",
		Debounce: 2 * time.Second,
	}
	age, cf := svc.ResolveEffectiveCDN(ctx, 1800, fallbackCF)
	if age != 1800 || !cf.Enabled || cf.ZoneID != "env-zone" || cf.APIToken != "env-tok" {
		t.Fatalf("未保存 DB 时应回退 fallback: age=%d cf=%+v", age, cf)
	}

	// 3. 保存后台 CDN 设置：Token 加密落库、审计日志脱敏、运行期优先使用后台值。
	if err := svc.EnsureCDNGroup(ctx); err != nil {
		t.Fatalf("EnsureCDNGroup: %v", err)
	}
	cur, err := svc.GetGroup(ctx, sysconfigcontract.GroupCDN)
	if err != nil {
		t.Fatalf("GetGroup: %v", err)
	}
	encTok, err := svc.EncryptCDNToken("cf-live-secret-token")
	if err != nil || encTok == "" || encTok == "cf-live-secret-token" {
		t.Fatalf("EncryptCDNToken 异常: enc=%q err=%v", encTok, err)
	}
	if _, err := svc.SetGroup(ctx, &sysconfigdto.SetGroupReq{
		GroupKey: sysconfigcontract.GroupCDN,
		Version:  cur.Version,
		Data: map[string]any{
			sysconfigcontract.KeyCDNEdgeMaxAge:    "3600",
			sysconfigcontract.KeyCDNCFEnabled:     "true",
			sysconfigcontract.KeyCDNCFAPITokenEnc: encTok,
			sysconfigcontract.KeyCDNCFZoneID:      "db-zone",
			sysconfigcontract.KeyCDNCFZoneMap:     "shop.example.com=z1",
			sysconfigcontract.KeyCDNCFScheme:      "https",
			sysconfigcontract.KeyCDNCFDebounce:    "3s",
		},
		UpdateBy: 1,
	}); err != nil {
		t.Fatalf("SetGroup: %v", err)
	}
	svc.InvalidateCDN()

	age, cf = svc.ResolveEffectiveCDN(ctx, 1800, fallbackCF)
	if age != 3600 || !cf.Enabled || cf.APIToken != "cf-live-secret-token" || cf.ZoneID != "db-zone" || cf.ZoneMap["shop.example.com"] != "z1" || cf.Debounce != 3*time.Second {
		t.Fatalf("保存后 ResolveEffectiveCDN 不符: age=%d cf=%+v", age, cf)
	}

	// 4. 审计日志不得泄漏任何 Token 明文或密文。
	var audits []sysconfigmodel.SettingAuditEntity
	if err := db.Where("setting_key = ?", "cdn.cf_api_token_enc").Find(&audits).Error; err != nil {
		t.Fatalf("query audit: %v", err)
	}
	if len(audits) != 1 || audits[0].NewValue != "[REDACTED]" {
		t.Fatalf("Token 审计日志必须脱敏为 [REDACTED]，实际 %+v", audits)
	}
}
