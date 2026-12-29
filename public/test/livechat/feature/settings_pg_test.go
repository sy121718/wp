package feature

import (
	"reflect"
	"testing"

	livechatdto "go_wp/internal/module/livechat/dto"
	livechatservice "go_wp/internal/module/livechat/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

func TestLivechatProjectSettings(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := t.Context()
	projects := projectservice.NewService(db)
	a, err := projects.Create(ctx, &projectdto.CreateReq{Name: "客服甲"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := projects.Create(ctx, &projectdto.CreateReq{Name: "客服乙"})
	if err != nil {
		t.Fatal(err)
	}
	if err := projects.SaveModuleSettings(ctx, a.ID, "content", json.RawMessage(`{"allow_comments":false}`)); err != nil {
		t.Fatal(err)
	}
	svc := livechatservice.NewService(livechatservice.ServiceDeps{DB: db, Projects: projects, ModuleSettings: projects})
	if _, err := svc.GetSettings(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	saved, err := svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID: a.ID, Enabled: true, WidgetTitle: "在线咨询", WelcomeText: "欢迎", Position: "bottom-left", ThemeColor: "#008888",
		RoleCode: "private-sales", SystemPrompt: "内部提示", HandoffKeywordsRaw: "订单,订货", MaxConcurrent: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 重新构造工程服务，从数据库读取，不能只验证同一个实例的缓存。
	reader := projectservice.NewService(db)
	fresh := livechatservice.NewService(livechatservice.ServiceDeps{DB: db, Projects: reader, ModuleSettings: reader})
	got, err := fresh.GetSettings(ctx, a.ID)
	if err != nil || !reflect.DeepEqual(got, saved) {
		t.Fatalf("工程配置没有完整保存 %+v %v", got, err)
	}
	raw, err := reader.GetModuleSettings(ctx, a.ID, "content")
	if err != nil {
		t.Fatal(err)
	}
	var sibling map[string]bool
	if err := json.Unmarshal(raw, &sibling); err != nil || !reflect.DeepEqual(sibling, map[string]bool{"allow_comments": false}) {
		t.Fatalf("客服设置覆盖了其他模块 %s %v", raw, err)
	}
	other, err := fresh.GetSettings(ctx, b.ID)
	if err != nil || other.ProjectID != b.ID || other.Enabled || other.SystemPrompt != "" || !other.HandoffEnabled {
		t.Fatalf("另一工程未保持默认配置 %+v %v", other, err)
	}
	public, err := svc.PublicConfig(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(public)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fields, map[string]any{
		"projectId": a.ID, "enabled": true, "handoffEnabled": false, "widgetTitle": "在线咨询",
		"welcomeText": "欢迎", "position": "bottom-left", "themeColor": "#008888",
	}) {
		t.Fatalf("公开外观与白名单不一致 %s", data)
	}
}
