package livechatservice

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	livechatdto "go_wp/internal/module/livechat/dto"
	"go_wp/pkg/clock"
	json "go_wp/pkg/jsonx"
)

func TestLivechatModuleSettings(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 34, 56, 0, time.UTC)
	ctx := clock.NewFake(now).With(t.Context())
	port := &stubModuleSettings{}
	svc := NewService(ServiceDeps{Projects: stubLcProjects{id: testLivechatProjectID}, ModuleSettings: port})
	def, err := svc.GetSettings(ctx, testLivechatProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if def.Enabled || !def.HandoffEnabled || def.WidgetTitle != "在线客服" || def.RoleCode != "sales" ||
		def.FirstReplyTimeoutSec != 60 || def.MaxConcurrent != 5 || def.MaxConsecutiveTimeouts != 2 || def.DailyAIBudget != 200000 ||
		!slices.Equal(def.HandoffKeywords, []string{"人工", "客服", "转人工", "投诉", "报价"}) {
		t.Fatalf("无配置时默认值不符 %+v", def)
	}
	key := [2]string{testLivechatProjectID, "livechat"}
	port.data = map[[2]string]json.RawMessage{key: json.RawMessage(`{"enabled":true,"handoff_enabled":false,"daily_ai_token_budget":0}`)}
	partial, err := svc.GetSettings(ctx, testLivechatProjectID)
	if err != nil || !partial.Enabled || partial.HandoffEnabled || partial.DailyAIBudget != 0 || partial.WidgetTitle != def.WidgetTitle {
		t.Fatalf("部分配置丢失显式值或默认值 %+v %v", partial, err)
	}
	saved, err := svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID: testLivechatProjectID, WidgetTitle: " 访客咨询 ", WelcomeText: " 您好 ", ThemeColor: "#112233", Position: "bottom-left",
		RoleCode: "support", HandoffKeywordsRaw: "售前，售后, 售前", SystemPrompt: " 内部提示 ", MaxConcurrent: 6, MaxConsecutiveTimeouts: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if port.reads != 2 || port.writes != 1 || len(port.data) != 1 {
		t.Fatalf("两次读取、一次整体写入应只使用同一工程配置，实际读 %d 写 %d", port.reads, port.writes)
	}
	var stored map[string]any
	if err := json.Unmarshal(port.data[key], &stored); err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"enabled": false, "widget_title": "访客咨询", "welcome_text": "您好", "theme_color": "#112233", "position": "bottom-left",
		"handoff_enabled": false, "role_code": "support", "first_reply_timeout_sec": 0.0, "max_concurrent": 6.0,
		"max_consecutive_timeouts": 3.0, "daily_ai_token_budget": 0.0, "handoff_keywords_json": []any{"售前", "售后"},
		"system_prompt": "内部提示", "update_time": now.Format(time.RFC3339),
	}
	if !reflect.DeepEqual(stored, expected) {
		t.Fatalf("工程模块配置内容不符 %s", port.data[key])
	}
	got, err := svc.GetSettings(ctx, testLivechatProjectID)
	if err != nil || !reflect.DeepEqual(saved, got) || got.HandoffKeywordsRaw != "售前, 售后" {
		t.Fatalf("读写配置不一致 %+v %v", got, err)
	}
}

func TestLivechatModuleSettingsFailures(t *testing.T) {
	ctx := t.Context()
	port := &stubModuleSettings{readErr: errors.New("读取失败"), writeErr: errors.New("保存失败")}
	svc := NewService(ServiceDeps{Projects: stubLcProjects{id: testLivechatProjectID}, ModuleSettings: port})
	if _, err := svc.GetSettings(ctx, testLivechatProjectID); !errors.Is(err, port.readErr) {
		t.Fatalf("读取失败不能回落默认值 %v", err)
	}
	req := &livechatdto.SettingsSaveReq{ProjectID: testLivechatProjectID, ThemeColor: "invalid"}
	if _, err := svc.SaveSettings(ctx, req); err == nil || port.writes != 0 {
		t.Fatalf("非法配置到达持久层 %v", err)
	}
	req.ThemeColor = ""
	if saved, err := svc.SaveSettings(ctx, req); !errors.Is(err, port.writeErr) || saved != nil {
		t.Fatalf("写入失败返回成功结果 %+v %v", saved, err)
	}
	port.readErr = nil
	port.data = map[[2]string]json.RawMessage{{testLivechatProjectID, "livechat"}: json.RawMessage(`{"enabled":true,"handoff_keywords_json":"bad"}`)}
	if _, err := svc.PublicConfig(ctx, testLivechatProjectID); err == nil {
		t.Fatal("配置损坏时不应发布部分解码的外观")
	}
	svc.moduleSettings = nil
	if _, err := svc.GetSettings(ctx, testLivechatProjectID); !errors.Is(err, errSettingsPortMissing) {
		t.Fatalf("缺少配置端口仍能读取 %v", err)
	}
	if _, err := svc.SaveSettings(ctx, req); !errors.Is(err, errSettingsPortMissing) {
		t.Fatalf("缺少配置端口仍能写入 %v", err)
	}
}
