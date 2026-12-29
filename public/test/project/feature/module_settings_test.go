package feature

import (
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

// 工程通用读口只向编译器提供开关。普通工程表单不能覆盖模块的受保护内容。
func TestProjectModuleProjectionAndConcurrentSave(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := t.Context()
	svc := projectservice.NewService(db)
	created, err := svc.Create(ctx, &projectdto.CreateReq{Name: "配置隔离", Settings: json.RawMessage(`{"locale":"en-US"}`)})
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	if _, err = svc.Detail(ctx, &projectdto.DetailReq{ID: id}); err != nil {
		t.Fatal(err)
	}
	configs := map[string]string{
		"inventory": `{"alert_enabled":false,"fallback_threshold":0}`,
		"purchase":  `{"code_prefix":"PO","require_receipt_voucher":false}`,
		"product":   `{"allow_comments":false}`,
		"livechat":  `{"enabled":true,"daily_ai_token_budget":0,"system_prompt":"仅客服读取","role_code":"私有角色"}`,
	}
	start, results := make(chan struct{}), make(chan error, len(configs)+1)
	for ns, value := range configs {
		go func() {
			<-start
			results <- svc.SaveModuleSettings(ctx, id, ns, json.RawMessage(value))
		}()
	}
	go func() {
		<-start
		_, err := svc.Update(ctx, &projectdto.UpdateReq{ID: id, Name: "已修改", Settings: created.Settings})
		results <- err
	}()
	close(start)
	for i := 0; i < len(configs)+1; i++ {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	check := func(r *projectdto.ProjectResp, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if r.Name != "已修改" || !jsonEqual(t, r.Settings, `{"locale":"en-US","modules":{"livechat":{"enabled":true}}}`) {
			t.Fatalf("工程读口泄漏模块配置、丢失开关或覆盖工程名 %s", r.Settings)
		}
	}
	check(svc.Detail(ctx, &projectdto.DetailReq{ID: id}))
	check(svc.Update(ctx, &projectdto.UpdateReq{ID: id, Name: "已修改", Settings: json.RawMessage(`{"locale":"en-US","modules":{"inventory":{},"livechat":{"enabled":false,"system_prompt":"越权回传"}},"Modules":{"livechat":{"enabled":false}}}`)}))
	fresh := projectservice.NewService(db)
	list, err := fresh.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for i := range list {
		if list[i].ID == id {
			check(&list[i], nil)
			found = true
		}
	}
	if !found {
		t.Fatal("工程列表缺少目标工程")
	}
	for ns, value := range configs {
		raw, err := fresh.GetModuleSettings(ctx, id, ns)
		if err != nil || !jsonEqual(t, raw, value) {
			t.Fatalf("工程保存或并发写覆盖模块 %s %s %v", ns, raw, err)
		}
	}
}
