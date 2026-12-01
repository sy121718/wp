package feature

import (
	"context"
	"testing"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/facing"
)

// TestTemplateVersionOptimisticLock 校验基础版本不一致返回冲突，一致则版本 +1 并留历史。
func TestTemplateVersionOptimisticLock(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	created, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "ver_tpl", Subject: "初版", BodyHTML: "<p>v1</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Version != 1 {
		t.Fatalf("新模板版本应为 1，实际 %d", created.Version)
	}

	// 用正确的 base_version 编辑 → 版本 2。
	updated, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "ver_tpl", Subject: "二版", BodyHTML: "<p>v2</p>", BaseVersion: 1,
	})
	if err != nil {
		t.Fatalf("乐观锁编辑失败: %v", err)
	}
	if updated.Version != 2 {
		t.Fatalf("编辑后版本应为 2，实际 %d", updated.Version)
	}

	// 用过期 base_version 编辑 → 冲突。
	_, err = f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "ver_tpl", Subject: "旧基线", BodyHTML: "<p>x</p>", BaseVersion: 1,
	})
	if err == nil {
		t.Fatal("过期基线应返回版本冲突")
	}
	fact, ok := facing.FactOf(err)
	if !ok || !fact.Business || fact.Key != mailenums.ErrTemplateVersionConflict {
		t.Fatalf("过期基线应返回版本冲突 key=%s，实际 %v", mailenums.ErrTemplateVersionConflict, err)
	}

	// 历史版本应保留 v1。
	tpls, _ := f.m.ListTemplates(ctx, "ver_tpl")
	versions, err := f.svc.ListTemplateVersions(ctx, tpls[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range versions {
		if v.Version == 1 && v.BodyHTML == "<p>v1</p>" {
			found = true
		}
	}
	if !found {
		t.Fatalf("历史版本应保留 v1，实际 %+v", versions)
	}
}
