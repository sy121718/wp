package l10nservice_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10nenums "go_wp/internal/module/l10n/enums"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

// stubEntityType 是测试专用实体类型：sys_localization.entity_type 无取值约束。
const stubEntityType = "batch_stub"

// stubProvider 是只读槽位 Provider 的最小实现：固定给出 title / intro 两个可译槽位。
type stubProvider struct {
	entityID string
}

func (p stubProvider) EntityType() string { return stubEntityType }

func (p stubProvider) VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error {
	if entityID != p.entityID {
		return l10n.ErrNotFound
	}
	return nil
}

func (p stubProvider) Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]l10n.SourceSlot, error) {
	return []l10n.SourceSlot{
		{Path: "title", Text: "标题", Kind: l10n.KindPlain},
		{Path: "intro", Text: "简介", Kind: l10n.KindPlain},
	}, nil
}

// newBatchService 装配只含 stubProvider 的本地化服务。
func newBatchService(t *testing.T, db *gorm.DB, entityID string) *l10nservice.Service {
	t.Helper()
	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(stubProvider{entityID: entityID}); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	return l10nservice.New(l10nservice.Deps{DB: db, Registry: registry})
}

// draftRowOf 在工程作用域内读回某个槽位行；不存在返回 ErrNotFound。
func draftRowOf(t *testing.T, svc *l10nservice.Service, db *gorm.DB, projectID, entityID, slotPath string) (l10n.Row, error) {
	t.Helper()
	slot := l10n.Slot{
		EntityType: stubEntityType, EntityID: entityID,
		SlotPath: slotPath, Lang: "en-US", FieldKind: l10n.KindPlain,
	}
	ctx := context.Background()
	return rls.InProjectScopeTx(ctx, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return svc.Model().Store().GetTx(ctx, tx, projectID, slot)
	})
}

// 批量写草稿必须全成或全败：第 2 条非法槽位时第 1 条也不得落库，错误定位到具体槽位。
func TestSaveDraftsAllOrNothing(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-batch")
	entityID := uuid.NewString()
	svc := newBatchService(t, db, entityID)

	written, err := svc.SaveDrafts(context.Background(), []l10nservice.DraftInput{
		{
			ProjectID: projectID, EntityType: stubEntityType, EntityID: entityID,
			SlotPath: "title", Lang: "en-US", Text: "About us", Engine: l10n.EngineImport,
		},
		{
			ProjectID: projectID, EntityType: stubEntityType, EntityID: entityID,
			SlotPath: "missing/slot", Lang: "en-US", Text: "x", Engine: l10n.EngineImport,
		},
	})
	if written != 0 {
		t.Fatalf("整批回滚时 written 必须为 0，实际 %d", written)
	}
	if !errors.Is(err, l10nenums.Err(l10nenums.ErrInvalidParam)) {
		t.Fatalf("第 2 条非法槽位应判 ErrInvalidParam，实际 %v", err)
	}
	fact, ok := facing.FactOf(err)
	if !ok || fact.Key != l10nenums.ErrInvalidParam {
		t.Fatalf("错误事实必须携带业务 key，实际 %+v ok=%v", fact, ok)
	}
	if !strings.Contains(err.Error(), l10nenums.DetailBatchRow) ||
		!strings.Contains(err.Error(), "index=2") ||
		!strings.Contains(err.Error(), "slot=missing/slot") ||
		!strings.Contains(err.Error(), "lang=en-US") {
		t.Fatalf("错误必须带受控定位明细（第 2 条 / 槽位 / 语种），实际 %q", err.Error())
	}

	if _, gerr := draftRowOf(t, svc, db, projectID, entityID, "title"); !errors.Is(gerr, l10n.ErrNotFound) {
		t.Fatalf("第 2 条失败时第 1 条不得落库，实际读回 err=%v", gerr)
	}
}

// 整批合法时一次事务写完全部槽位，条数与草稿文本都要落库。
func TestSaveDraftsWritesWholeBatch(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-batch-ok")
	entityID := uuid.NewString()
	svc := newBatchService(t, db, entityID)

	written, err := svc.SaveDrafts(context.Background(), []l10nservice.DraftInput{
		{
			ProjectID: projectID, EntityType: stubEntityType, EntityID: entityID,
			SlotPath: "title", Lang: "en-US", Text: "About us", Engine: l10n.EngineImport,
		},
		{
			ProjectID: projectID, EntityType: stubEntityType, EntityID: entityID,
			SlotPath: "intro", Lang: "en-US", Text: "Intro text", Engine: l10n.EngineImport,
		},
	})
	if err != nil {
		t.Fatalf("批量写草稿失败：%v", err)
	}
	if written != 2 {
		t.Fatalf("written = %d, want 2", written)
	}
	for path, want := range map[string]string{"title": "About us", "intro": "Intro text"} {
		row, rerr := draftRowOf(t, svc, db, projectID, entityID, path)
		if rerr != nil {
			t.Fatalf("槽位 %s 未落库：%v", path, rerr)
		}
		if row.DraftText == nil || *row.DraftText != want {
			t.Fatalf("槽位 %s 草稿 = %v, want %q", path, row.DraftText, want)
		}
	}
}

// 空切片不进事务：直接返回 (0, nil)。
func TestSaveDraftsEmptyBatch(t *testing.T) {
	svc := l10nservice.New(l10nservice.Deps{})
	if written, err := svc.SaveDrafts(context.Background(), nil); written != 0 || err != nil {
		t.Fatalf("空批量应返回 (0, nil)，实际 (%d, %v)", written, err)
	}
}
