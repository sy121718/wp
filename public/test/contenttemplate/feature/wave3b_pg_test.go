package feature

import (
	"context"
	"net/http"
	"sync"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	"go_wp/pkg/facing"
)

func TestWave3BActivateConcurrentAndMissing(t *testing.T) {
	env := newContentTemplateAdminEnv(t)
	if env == nil {
		return
	}
	ctx := context.Background()
	t1 := env.create(t, "页眉 1", "header")
	t2 := env.create(t, "页眉 2", "header")
	t3 := env.create(t, "页眉 3", "header")

	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i, tpl := range []*contenttemplatedto.TemplateResp{t1, t2, t3} {
		wg.Add(1)
		go func(idx int, id string) {
			defer wg.Done()
			_, errs[idx] = env.templates.Activate(ctx, &contenttemplatedto.ActivateReq{ID: id})
		}(i, tpl.ID)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("并发 Activate[%d] 不应失败或撞唯一索引：%v", i, err)
		}
	}
	list, err := env.templates.List(ctx, &contenttemplatedto.ListReq{ProjectID: env.projectID, EntityType: "header"})
	if err != nil {
		t.Fatalf("列出模板失败：%v", err)
	}
	defaults := 0
	for _, item := range list {
		if item.IsDefault {
			defaults++
		}
	}
	if defaults != 1 {
		t.Fatalf("并发激活后应有且仅有一个默认模板，实际 %d", defaults)
	}
}

func TestWave3BBindSiteDefaultStatuses(t *testing.T) {
	env := newContentTemplateAdminEnv(t)
	if env == nil {
		return
	}
	ctx := context.Background()
	tpl := env.create(t, "页眉", "header")
	bindSvc := contenttemplateservice.NewSiteTemplateBindingService(env.db)

	err := bindSvc.BindSiteDefault(ctx, env.projectID, "00000000-0000-4000-8000-000000000001", "header", "detail", "00000000-0000-4000-8000-000000000002")
	if status, ok := facing.StatusOf(err); !ok || status != http.StatusNotFound {
		t.Fatalf("模板不存在应返回 404 业务错误，实际 status=%d ok=%v err=%v", status, ok, err)
	}
	err = bindSvc.BindSiteDefault(ctx, env.projectID, "00000000-0000-4000-8000-000000000001", "footer", "detail", tpl.ID)
	if status, ok := facing.StatusOf(err); !ok || status != http.StatusBadRequest {
		t.Fatalf("实体类型不匹配应返回 400 业务错误，实际 status=%d ok=%v err=%v", status, ok, err)
	}
}
