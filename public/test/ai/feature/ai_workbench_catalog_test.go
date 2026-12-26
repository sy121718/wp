package feature

import (
	"context"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

func TestWorkbenchProviderCatalog(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	svc := aiservice.NewService(db, testCipherSecret, nil)
	svc.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Access: func(uid int64) (aiservice.WorkbenchAccess, error) {
		return aiservice.WorkbenchAccess{Chat: uid == 10}, nil
	}}})
	tasks := aiservice.NewTaskService(db, svc)
	tools := aiservice.NewOpenAPIToolProvider(nil, nil)
	tools.LinkAssistant(svc)
	bootstrap := func() *aidto.WorkbenchBootstrapResp {
		t.Helper()
		res, err := tasks.WorkbenchBootstrap(ctx, 10, &aidto.WorkbenchBootstrapQueryReq{}, tools)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	gateway, err := svc.SaveProvider(ctx, &aidto.SaveProviderReq{
		ProviderKey: "private-gateway", DisplayName: "自建接入", APIKey: testPlainKey,
		Protocol: aienums.ProtocolOpenAIResponses, BaseURL: "https://private.example.invalid/api",
	})
	if err != nil {
		t.Fatal(err)
	}
	gateway, err = svc.SaveModels(ctx, &aidto.SaveModelsReq{ProviderID: gateway.ID, Version: gateway.Version, Models: []aidto.ModelEntry{
		{ID: "text-embedding-3-small"}, {ID: "rerank-test"}, {ID: "image-only", InputTypes: []string{"image"}, ContextWindow: 1000}, {ID: "custom", DisplayName: "我的模型", ContextWindow: 12345},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []aidto.SaveProviderReq{
		{ProviderKey: "missing-key", DisplayName: "未配置", BaseURL: "https://no-key.example.invalid/api"},
		{ProviderKey: "missing-endpoint", DisplayName: "缺地址", APIKey: testPlainKey},
		{ProviderKey: "deepseek", APIKey: testPlainKey},
	} {
		p, err := svc.SaveProvider(ctx, &row)
		if err != nil {
			t.Fatal(err)
		}
		models := []aidto.ModelEntry{{ID: "custom"}}
		if p.ProviderKey == "deepseek" {
			models = nil
		}
		if _, err = svc.SaveModels(ctx, &aidto.SaveModelsReq{ProviderID: p.ID, Version: p.Version, Models: models}); err != nil {
			t.Fatal(err)
		}
	}
	b := bootstrap()
	if len(b.Providers) != 1 || b.DefaultProvider != "private-gateway" || b.DefaultModel != "custom" || len(b.Providers[0].Models) != 1 || b.Providers[0].Models[0].ContextWindow != 12345 || len(b.Projects) != 0 || len(b.Skills) != 0 || len(b.SuggestedPrompts) != 0 {
		t.Fatalf("工作台模型选择不符 %+v", b)
	}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{testPlainKey, "private.example.invalid", "hasApiKey", "baseUrl", "protocol", "knowledge_search"} {
		if strings.Contains(string(raw), s) {
			t.Fatalf("初始化响应暴露非工作台字段或无权入口 %q", s)
		}
	}
	for _, pair := range [][2]string{{"", ""}, {"private-gateway", "custom"}} {
		key, id, e := svc.ResolveWorkbenchModel(ctx, pair[0], pair[1])
		if e != nil || key != b.DefaultProvider || id != b.DefaultModel {
			t.Fatalf("默认与显式选择不一致 %q/%q %v", key, id, e)
		}
	}
	for _, pair := range [][2]string{{"", "custom"}, {"private-gateway", ""}, {"private-gateway", "text-embedding-3-small"}, {"missing-key", "custom"}, {"missing-endpoint", "custom"}, {"private-gateway", "removed"}, {"missing", "custom"}, {"deepseek", "deepseek-flash"}} {
		if _, _, err = svc.ResolveWorkbenchModel(ctx, pair[0], pair[1]); err == nil {
			t.Fatalf("不可用模型被选择 %v", pair)
		}
	}
	if _, err = svc.SetProviderStatus(ctx, &aidto.SetStatusReq{ID: gateway.ID, Version: gateway.Version, Status: aienums.StatusDisabled}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = svc.ResolveWorkbenchModel(ctx, gateway.ProviderKey, "custom"); err == nil {
		t.Fatal("旧客户端仍可选择已停用供应商")
	}
	if b = bootstrap(); len(b.Providers) != 0 || b.DefaultModel != "" || b.DefaultProvider != "" {
		t.Fatalf("无可用供应商时发生回退 %+v", b)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if b, err = tasks.WorkbenchBootstrap(cancelled, 10, &aidto.WorkbenchBootstrapQueryReq{}, tools); err == nil || b != nil {
		t.Fatal("目录读取失败不能返回成功空列表")
	}
}
