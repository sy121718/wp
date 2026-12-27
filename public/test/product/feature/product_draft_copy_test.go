package feature

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/facing"
)

func TestProductDraftCopy(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	price := 35.75
	p, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "轻便水壶", Slug: "bottle", Subtitle: "原副标题", DefaultPrice: &price})
	if err != nil {
		t.Fatal(err)
	}
	get := func() *productdto.ProductResp {
		t.Helper()
		v, e := f.svc.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	current := get()
	if len(current.DraftRevision) != 64 {
		t.Fatal("缺少草稿版本")
	}
	subtitle, title, description := "轻便随行杯", "便携水壶", "不锈钢随行水壶"
	req := productdto.DraftCopyReq{ProjectID: f.projectID, ProductID: p.ID, Revision: current.DraftRevision, Subtitle: &subtitle}
	preview, err := f.svc.DraftCopy(ctx, &req, "tester", true)
	if err != nil || !preview.DryRun || preview.WouldAffectCount != 1 || preview.ID != "" {
		t.Fatalf("预演失败 %v %v", preview, err)
	}
	if v := get(); v.DraftRevision != req.Revision || v.Subtitle != current.Subtitle {
		t.Fatal("预演改动商品")
	}
	other, err := projectservice.NewService(f.db).Create(ctx, &projectdto.CreateReq{Name: "另一工程"})
	if err != nil {
		t.Fatal(err)
	}
	cross := req
	cross.ProjectID = other.ID
	for _, dry := range []bool{false, true} {
		if _, e := f.svc.DraftCopy(ctx, &cross, "tester", dry); e == nil {
			t.Fatal("允许跨工程操作")
		}
	}
	audit := f.changes
	injected := errors.New("审计失败")
	f.rewireProductChanges(t, &failingChangesPort{err: injected})
	if _, e := f.svc.DraftCopy(ctx, &req, "tester", false); !errors.Is(e, injected) {
		t.Fatalf("未触发审计失败 %v", e)
	}
	if v := get(); v.DraftRevision != req.Revision || v.Subtitle != current.Subtitle {
		t.Fatal("审计失败未回滚")
	}
	f.rewireProductChanges(t, audit)
	// 并发确认只允许一个请求成功，另一个必须遇到旧版本。
	results := make(chan error, 2)
	for range 2 {
		go func() {
			v, e := f.svc.DraftCopy(ctx, &req, "tester", false)
			if e == nil && (v.DryRun || v.ID != p.ID) {
				e = errors.New("未返回实际写入标识")
			}
			results <- e
		}()
	}
	ok, stale := 0, 0
	for range 2 {
		e := <-results
		if e == nil {
			ok++
		} else if code, _ := facing.StatusOf(e); code == http.StatusConflict {
			stale++
		} else {
			t.Fatal(e)
		}
	}
	if ok != 1 || stale != 1 {
		t.Fatalf("写入 %d 冲突 %d", ok, stale)
	}
	edited := get()
	if edited.DraftRevision == current.DraftRevision || edited.Subtitle != subtitle || edited.SEOTitle != "" || edited.Status != productenums.StatusDraft {
		t.Fatal("商品副标题变更越界")
	}
	seo := productdto.DraftCopyReq{ProjectID: f.projectID, ProductID: p.ID, Revision: edited.DraftRevision, SEOTitle: &title, SEODescription: &description}
	if _, e := f.svc.DraftCopy(ctx, &seo, "tester", true); e != nil {
		t.Fatal(e)
	}
	if _, e := f.svc.DraftCopy(ctx, &seo, "tester", false); e != nil {
		t.Fatal(e)
	}
	final := get()
	if final.SEOTitle != title || final.SEODescription != description || final.Subtitle != subtitle || final.Name != p.Name || final.Status != productenums.StatusDraft || final.DefaultPrice == nil || *final.DefaultPrice != price {
		t.Fatal("SEO 修改影响其他字段")
	}
	if err := f.svc.UpdateStatus(ctx, &productdto.ProductStatusReq{ID: p.ID, ProjectID: f.projectID, Status: productenums.StatusArchived}); err != nil {
		t.Fatal(err)
	}
	req.Revision = final.DraftRevision
	for _, dry := range []bool{true, false} {
		if _, e := f.svc.DraftCopy(ctx, &req, "tester", dry); e == nil || !strings.Contains(e.Error(), productenums.ErrDraftChanged) {
			t.Fatalf("归档后仍可操作 %v", e)
		}
	}
	if get().DraftRevision != "" {
		t.Fatal("归档商品不应有草稿版本")
	}
}
