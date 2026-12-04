package feature

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10nservice "go_wp/internal/module/l10n/service"
	pagemodel "go_wp/internal/module/page/model"
	pageservice "go_wp/internal/module/page/service"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

// recordingInvalidator 记录发布失效调用：只关心「哪些依赖键被打标」。
type recordingInvalidator struct {
	keys []publish.DepKey
}

func (r *recordingInvalidator) Invalidate(_ context.Context, kind, key string) {
	r.keys = append(r.keys, publish.DepKey{Kind: kind, Key: key})
}

func (r *recordingInvalidator) reset() { r.keys = nil }

func newPageL10nServiceWithInvalidator(t *testing.T, db *gorm.DB, pageModel *pagemodel.Model,
	inv l10nservice.DependencyInvalidator) *l10nservice.Service {
	t.Helper()
	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageservice.NewL10nProvider(pageModel)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	return l10nservice.New(l10nservice.Deps{DB: db, Registry: registry, Invalidator: inv})
}

// 失效链路：只有生效写与删除打标；草稿写入不上线也不失效。
func TestL10nInvalidationChain(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-invalidation")

	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	inv := &recordingInvalidator{}
	svc := newPageL10nServiceWithInvalidator(t, db, pagemodel.NewPageModel(db), inv)
	ctx := context.Background()
	wantKey := publish.L10nKey(l10n.EntityPage, pageID).Key

	row, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/text", Lang: "en-US", Text: "About us",
	})
	if err != nil {
		t.Fatalf("写草稿失败：%v", err)
	}
	if len(inv.keys) != 0 {
		t.Fatalf("草稿写入不得触发发布失效，实际 %v", inv.keys)
	}

	if _, err = svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/text", Lang: "en-US", ExpectedVersion: row.Version,
	}); err != nil {
		t.Fatalf("审核失败：%v", err)
	}
	assertInvalidated(t, inv, publish.DepKindL10n, wantKey)

	inv.reset()
	if err = svc.RestoreDefault(ctx, projectID, l10n.EntityPage, pageID, "node/hd1/text", "en-US"); err != nil {
		t.Fatalf("恢复默认失败：%v", err)
	}
	assertInvalidated(t, inv, publish.DepKindL10n, wantKey)

	// 恢复默认后两侧皆空，行已删除；再写一条草稿才有可清理的事实。
	if _, err = svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/text", Lang: "en-US", Text: "About us again",
	}); err != nil {
		t.Fatalf("重写草稿失败：%v", err)
	}
	inv.reset()
	if _, err = svc.PurgeEntity(ctx, projectID, l10n.EntityPage, pageID); err != nil {
		t.Fatalf("清理实体失败：%v", err)
	}
	assertInvalidated(t, inv, publish.DepKindL10n, wantKey)
}

func assertInvalidated(t *testing.T, inv *recordingInvalidator, kind, key string) {
	t.Helper()
	if len(inv.keys) == 0 {
		t.Fatalf("应触发 %s 依赖失效", kind)
	}
	for _, k := range inv.keys {
		if k.Kind == kind && k.Key == key {
			return
		}
	}
	t.Fatalf("未命中依赖键 (%s, %s)，实际 %v", kind, key, inv.keys)
}
