package feature

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/crypto"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

// TestSyncProjectStoresGSCAndGA4 用假提供方走完整采集落库：
// 令牌刷新、GSC 日/查询/页面/国家/设备、GA4 日/落地页都要落库。
func TestSyncProjectStoresGSCAndGA4(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/token"):
			_, _ = w.Write([]byte(`{"access_token":"access","expires_in":3600}`))
		case strings.HasSuffix(r.URL.Path, "/searchAnalytics/query"):
			var req struct {
				Dimensions []string `json:"dimensions"`
			}
			_ = json.Unmarshal(body, &req)
			key := "2026-11-20"
			if len(req.Dimensions) > 1 {
				_, _ = w.Write([]byte(`{"rows":[{"keys":["vape","https://example.com/a"],"clicks":5,"impressions":100,"ctr":0.05,"position":4}]}`))
				return
			}
			if len(req.Dimensions) > 0 {
				switch req.Dimensions[0] {
				case "query":
					key = "vape"
				case "page":
					key = "https://example.com/a"
				case "country":
					key = "US"
				case "device":
					key = "MOBILE"
				}
			}
			_, _ = w.Write([]byte(`{"rows":[{"keys":["` + key + `"],"clicks":5,"impressions":100,"ctr":0.05,"position":4}]}`))
		case strings.HasSuffix(r.URL.Path, ":runReport"):
			var req struct {
				Dimensions []struct {
					Name string `json:"name"`
				} `json:"dimensions"`
			}
			_ = json.Unmarshal(body, &req)
			if len(req.Dimensions) > 0 && req.Dimensions[0].Name == "landingPage" {
				_, _ = w.Write([]byte(`{"rows":[{"dimensionValues":[{"value":"/"}],"metricValues":[{"value":"7"},{"value":"5"}]}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"rows":[{"dimensionValues":[{"value":"2026-11-20"}],"metricValues":[{"value":"10"},{"value":"8"},{"value":"20"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := seoservice.NewServiceWithOptions(db, "test-cipher-secret", nil, seoservice.ServiceOptions{
		HTTPClient:   server.Client(),
		TokenURL:     server.URL + "/token",
		GSCSearchURL: server.URL + "/gsc",
		GA4ReportURL: server.URL + "/ga4",
		Now:          func() time.Time { return now },
	})

	projectID := "11111111-1111-1111-1111-111111111111"
	if err := db.Table("projects").Create(&struct {
		ID        string           `gorm:"column:id;primaryKey"`
		Name      string           `gorm:"column:name"`
		Settings  seomodel.RawJSON `gorm:"column:settings;type:jsonb"`
		CreatedAt time.Time        `gorm:"column:create_time;autoCreateTime"`
		UpdatedAt time.Time        `gorm:"column:update_time;autoUpdateTime"`
	}{ID: projectID, Name: "测试站", Settings: seomodel.RawJSON(`{}`)}).Error; err != nil {
		t.Fatalf("造工程失败: %v", err)
	}
	if err := svc.SaveBindings(ctx, projectID, "sc-domain:example.com", "123"); err != nil {
		t.Fatalf("造绑定失败: %v", err)
	}
	if err := svc.SaveGoogleClient(ctx, &seodto.GoogleClientReq{ClientID: "cid", ClientSecret: "secret"}); err != nil {
		t.Fatalf("保存客户端失败: %v", err)
	}

	// 测试里直接补 refresh_token：生产由 OAuth 回调完成。
	var row struct {
		CredentialCiphertext string `gorm:"column:credential_ciphertext"`
	}
	if err := db.Table("seo_provider_connections").Select("credential_ciphertext").
		Where("provider = ?", seoenums.ProviderGoogle).Take(&row).Error; err != nil {
		t.Fatalf("读连接失败: %v", err)
	}
	plain, err := crypto.Decrypt(row.CredentialCiphertext, "test-cipher-secret")
	if err != nil {
		t.Fatalf("解密凭据失败: %v", err)
	}
	var creds map[string]any
	if err := json.Unmarshal([]byte(plain), &creds); err != nil {
		t.Fatalf("解析凭据失败: %v", err)
	}
	creds["refresh_token"] = "refresh"
	raw, _ := json.Marshal(creds)
	encrypted, err := crypto.Encrypt(string(raw), "test-cipher-secret")
	if err != nil {
		t.Fatalf("加密凭据失败: %v", err)
	}
	if err := db.Table("seo_provider_connections").Where("provider = ?", seoenums.ProviderGoogle).
		Updates(map[string]any{"credential_ciphertext": encrypted, "status": seoenums.StatusConnected}).Error; err != nil {
		t.Fatalf("写回令牌失败: %v", err)
	}

	if err := svc.SyncProject(ctx, projectID, 7); err != nil {
		t.Fatalf("同步失败: %v", err)
	}

	for _, provider := range []string{seoenums.ProviderGSC, seoenums.ProviderGA4} {
		var count int64
		if err := db.Table("seo_daily_metrics").
			Where("project_id = ? AND provider = ?", projectID, provider).Count(&count).Error; err != nil {
			t.Fatalf("统计 %s 指标失败: %v", provider, err)
		}
		if count == 0 {
			t.Fatalf("%s 日指标未落库", provider)
		}
	}

	var pairCount int64
	if err := db.Table("seo_gsc_rows").
		Joins("JOIN seo_collections c ON c.project_id = seo_gsc_rows.project_id AND c.id = seo_gsc_rows.collection_id").
		Where("seo_gsc_rows.project_id = ? AND c.kind = ? AND seo_gsc_rows.query IS NOT NULL AND seo_gsc_rows.page IS NOT NULL",
			projectID, "query_page").Count(&pairCount).Error; err != nil {
		t.Fatalf("统计 query+page 行失败: %v", err)
	}
	if pairCount == 0 {
		t.Fatal("query+page 批次未落库")
	}

	top, err := svc.TrafficTop(ctx, projectID, "query", 10)
	if err != nil || len(top) != 1 || top[0].Key != "vape" {
		t.Fatalf("查询批次未落库: %v %+v", err, top)
	}
	landing, err := svc.TrafficLanding(ctx, projectID, 10)
	if err != nil || len(landing) != 1 || landing[0].Key != "/" {
		t.Fatalf("落地页批次未落库: %v %+v", err, landing)
	}

	kpiResp, err := svc.TrafficKPI(ctx, projectID, 7)
	if err != nil || !kpiResp.Metrics.HasGSC || !kpiResp.Metrics.HasGA4 {
		t.Fatalf("TrafficKPI 应包含 GSC 与 GA4 汇总: %+v err=%v", kpiResp, err)
	}
	cmpResp, err := svc.TrafficPagesCompare(ctx, projectID, 7, 10)
	if err != nil || len(cmpResp.Rows) != 2 {
		t.Fatalf("TrafficPagesCompare 应合并 / 与 /a 两行页面对照，实际: %+v err=%v", cmpResp, err)
	}
}
