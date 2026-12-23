package feature

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"

	"gorm.io/gorm"
)

func TestWave3BListDateFilterUsesUpdateTime(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	ctx := context.Background()

	art, err := svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: projectID, EntityType: "article", Slug: "updated-filter-art",
		Data: map[string]any{"title": "按更新时间筛选"},
	})
	if err != nil {
		t.Fatalf("创建文章失败：%v", err)
	}
	oldCreated := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	newUpdated := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		return tx.Exec("UPDATE contents SET create_time = ?, update_time = ? WHERE id = ?", oldCreated, newUpdated, art.ID).Error
	}); err != nil {
		t.Fatalf("更新时间戳失败：%v", err)
	}

	hit, err := svc.ListPage(ctx, &contentdto.ListPageReq{
		ProjectID: projectID, EntityType: "article", DateFrom: "2026-12-19", DateTo: "2026-12-21", Page: 1, Limit: 20,
	})
	if err != nil || hit.Total != 1 || hit.Items[0].ID != art.ID {
		t.Fatalf("按 update_time 区间应命中文章：err=%v total=%d", err, hit.Total)
	}
	miss, err := svc.ListPage(ctx, &contentdto.ListPageReq{
		ProjectID: projectID, EntityType: "article", DateFrom: "2025-01-01", DateTo: "2025-01-02", Page: 1, Limit: 20,
	})
	if err != nil || miss.Total != 0 {
		t.Fatalf("按旧 create_time 区间不应命中文章：err=%v total=%d", err, miss.Total)
	}
}

func TestWave3BSearchArticlesFiltersAllowedIDsBeforeLimit(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	ctx := context.Background()

	pub, err := svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: projectID, EntityType: "article", Slug: "pub-target",
		Data: map[string]any{"title": "目标关键词已发布", "excerpt": "摘要"},
	})
	if err != nil {
		t.Fatalf("创建已发布文章失败：%v", err)
	}
	oldTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		return tx.Exec("UPDATE contents SET update_time = ? WHERE id = ?", oldTime, pub.ID).Error
	}); err != nil {
		t.Fatalf("更新时间戳失败：%v", err)
	}
	for i := 0; i < 25; i++ {
		if _, err := svc.Create(ctx, &contentdto.CreateReq{
			ProjectID: projectID, EntityType: "article", Slug: fmt.Sprintf("draft-%d", i),
			Data: map[string]any{"title": fmt.Sprintf("目标关键词草稿 %d", i)},
		}); err != nil {
			t.Fatalf("创建草稿失败：%v", err)
		}
	}

	hits, err := svc.SearchArticles(ctx, projectID, "目标关键词", []string{pub.ID}, 8)
	if err != nil {
		t.Fatalf("检索失败：%v", err)
	}
	if len(hits) != 1 || hits[0].ID != pub.ID {
		t.Fatalf("大量较新草稿不得挤掉已发布搜索结果，实际 %+v", hits)
	}
}

func TestWave3BArticleL10nProviderRejectsCategory(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	ctx := context.Background()

	cat, err := svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, Slug: "cat-l10n",
		Data: map[string]any{"title": "分类标题"},
	})
	if err != nil {
		t.Fatalf("创建分类失败：%v", err)
	}
	art, err := svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticle, Slug: "art-l10n",
		Data: map[string]any{"title": "文章标题"},
	})
	if err != nil {
		t.Fatalf("创建文章失败：%v", err)
	}
	provider := svc.L10nProvider()
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		if err := provider.VerifyOwner(ctx, tx, projectID, cat.ID); !errors.Is(err, l10n.ErrNotFound) {
			t.Errorf("VerifyOwner 应拒绝文章分类，实际 %v", err)
		}
		if _, err := provider.Slots(ctx, tx, projectID, cat.ID); !errors.Is(err, l10n.ErrNotFound) {
			t.Errorf("Slots 应拒绝文章分类，实际 %v", err)
		}
		batchProvider, ok := provider.(interface {
			SlotsBatch(context.Context, *gorm.DB, string, []string) (map[string][]l10n.SourceSlot, error)
		})
		if !ok {
			t.Fatal("articleL10nProvider 应实现 SlotsBatch")
		}
		batch, err := batchProvider.SlotsBatch(ctx, tx, projectID, []string{cat.ID, art.ID})
		if err != nil {
			return err
		}
		if _, ok := batch[cat.ID]; ok {
			t.Errorf("SlotsBatch 不应返回文章分类槽位")
		}
		if len(batch[art.ID]) == 0 {
			t.Errorf("SlotsBatch 应返回文章槽位")
		}
		return nil
	}); err != nil {
		t.Fatalf("校验失败：%v", err)
	}
}

func TestWave3BCategoryConcurrentCycleGuard(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	svc := contentservice.NewService(db, nil, nil)
	projectID := seedContentProject(t, db)
	ctx := context.Background()

	catA, err := svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, Slug: "cycle-a",
		Data: map[string]any{"title": "A"},
	})
	if err != nil {
		t.Fatalf("创建 A 失败：%v", err)
	}
	catB, err := svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, Slug: "cycle-b",
		Data: map[string]any{"title": "B"},
	})
	if err != nil {
		t.Fatalf("创建 B 失败：%v", err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, errs[0] = svc.Update(ctx, &contentdto.UpdateReq{
			ProjectID: projectID, ID: catA.ID, Data: map[string]any{"title": "A", "parentId": catB.ID},
		})
	}()
	go func() {
		defer wg.Done()
		_, errs[1] = svc.Update(ctx, &contentdto.UpdateReq{
			ProjectID: projectID, ID: catB.ID, Data: map[string]any{"title": "B", "parentId": catA.ID},
		})
	}()
	wg.Wait()

	if errs[0] == nil && errs[1] == nil {
		t.Fatalf("并发互指父子不应同时成功产生环")
	}
	gotA, _ := svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: catA.ID})
	gotB, _ := svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: catB.ID})
	if gotA.Data["parentId"] == catB.ID && gotB.Data["parentId"] == catA.ID {
		t.Fatalf("分类表出现了环：A.parent=%v B.parent=%v", gotA.Data["parentId"], gotB.Data["parentId"])
	}
}
