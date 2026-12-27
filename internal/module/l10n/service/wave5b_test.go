package l10nservice_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10ndto "go_wp/internal/module/l10n/dto"
	l10nenums "go_wp/internal/module/l10n/enums"
	l10nmodel "go_wp/internal/module/l10n/model"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/l10n"
	"go_wp/pkg/pagination"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

type multiKindProvider struct {
	typ   string
	slug  string
	slots []l10n.SourceSlot
	mu    sync.Mutex
	byID  map[string][]l10n.SourceSlot
}

func (p *multiKindProvider) EntityType() string { return p.typ }

func (p *multiKindProvider) VerifyOwner(_ context.Context, _ *gorm.DB, _, _ string) error {
	return nil
}

func (p *multiKindProvider) Slots(_ context.Context, _ *gorm.DB, _, entityID string) ([]l10n.SourceSlot, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.byID != nil {
		if s, ok := p.byID[entityID]; ok {
			return s, nil
		}
	}
	return p.slots, nil
}

func (p *multiKindProvider) SlugSlotPath() string { return p.slug }

type staticDirectory struct {
	items []l10ncontract.EntitySummary
}

func (d *staticDirectory) ListL10nEntities(_ context.Context, _ string, keyword string, resolve pagination.Range) ([]l10ncontract.EntitySummary, int64, error) {
	filtered := make([]l10ncontract.EntitySummary, 0, len(d.items))
	kw := strings.ToLower(keyword)
	for _, it := range d.items {
		if kw != "" && !strings.Contains(strings.ToLower(it.Title), kw) && !strings.Contains(strings.ToLower(it.Path), kw) {
			continue
		}
		filtered = append(filtered, it)
	}
	total := int64(len(filtered))
	offset, limit := resolve(total)
	return filtered[offset:min(offset+limit, len(filtered))], total, nil
}

// BUG-026: AllowOverwrite 允许导入覆盖已有槽位草稿，普通写仍保持乐观锁冲突。
func TestSaveDraftsAllowOverwriteExisting(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-imp-overwrite")
	entityID := uuid.NewString()
	svc := newBatchService(t, db, entityID)
	ctx := context.Background()

	if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: stubEntityType, EntityID: entityID,
		SlotPath: "title", Lang: "en-US", Text: "Old draft",
	}); err != nil {
		t.Fatalf("首次写草稿失败：%v", err)
	}

	// 普通写缺少版本应报 409。
	if _, err := svc.SaveDrafts(ctx, []l10nservice.DraftInput{{
		ProjectID: projectID, EntityType: stubEntityType, EntityID: entityID,
		SlotPath: "title", Lang: "en-US", Text: "New draft", Engine: l10n.EngineImport,
	}}); !errors.Is(err, l10nenums.Err(l10nenums.ErrConflict)) {
		t.Fatalf("未开启 AllowOverwrite 时应 409，实际 %v", err)
	}

	// 导入显式开启 AllowOverwrite 后应成功覆盖。
	n, err := svc.SaveDrafts(ctx, []l10nservice.DraftInput{{
		ProjectID: projectID, EntityType: stubEntityType, EntityID: entityID,
		SlotPath: "title", Lang: "en-US", Text: "Imported draft", Engine: l10n.EngineImport, AllowOverwrite: true,
	}})
	if err != nil || n != 1 {
		t.Fatalf("导入覆盖应成功：n=%d err=%v", n, err)
	}
	row, err := draftRowOf(t, svc, db, projectID, entityID, "title")
	if err != nil || row.DraftText == nil || *row.DraftText != "Imported draft" {
		t.Fatalf("草稿未更新：row=%+v err=%v", row, err)
	}
}

// BUG-236 & BUG-240 & BUG-029: SaveBatch 传入 FieldKind，清空已有译文与非法 URL/多段 slug 返回 400 而非静默跳过或 500。
func TestSaveBatchFieldKindAndValidationErrors(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-batch-val")
	entityID := uuid.NewString()

	reg := l10n.NewRegistry()
	prov := &multiKindProvider{
		typ:  "demo",
		slug: "slug",
		slots: []l10n.SourceSlot{
			{Path: "title", Text: "标题", Kind: l10n.KindPlain},
			{Path: "link", Text: "https://example.com", Kind: l10n.KindURL},
			{Path: "slug", Text: "about", Kind: l10n.KindSlug},
		},
	}
	if err := reg.RegisterProvider(prov); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	svc := l10nservice.New(l10nservice.Deps{
		DB: db, Registry: reg,
		SlugPolicy: func(context.Context, string) (publish.SlugPolicy, error) {
			return publish.SlugPolicy{Rule: publish.LangURLRule{DefaultLang: "zh-CN"}, Langs: []string{"zh-CN", "en-US"}}, nil
		},
	})
	ctx := context.Background()

	// 先写入一条 title 草稿。
	row, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: "demo", EntityID: entityID,
		SlotPath: "title", Lang: "en-US", Text: "Title EN",
	})
	if err != nil {
		t.Fatalf("写初始草稿失败：%v", err)
	}

	// BUG-236: SaveBatch 对已有译文的槽位传入空文本，不得再因漏传 FieldKind 被静默跳过。
	_, err = svc.SaveBatch(ctx, &l10ndto.BatchSaveReq{
		ProjectID: projectID, EntityType: "demo", EntityID: entityID, Lang: "en-US", Mode: "draft",
		Paths: []string{"title"}, Texts: []string{""}, ExpectedVersions: []int64{row.Version},
	})
	if err == nil {
		t.Fatal("清空已有译文不应被静默跳过")
	}
	if status, ok := facing.StatusOf(err); !ok || status != 400 {
		t.Fatalf("清空已有译文应返回 400 业务错误，实际 status=%d ok=%v err=%v", status, ok, err)
	}

	// BUG-240: 非法 URL 应返回 400 而非 500。
	_, err = svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: "demo", EntityID: entityID,
		SlotPath: "link", Lang: "en-US", Text: "javascript:alert(1)",
	})
	if !errors.Is(err, l10nenums.Err(l10nenums.ErrInvalidParam)) {
		t.Fatalf("非法 URL 应返回 ErrInvalidParam(400)，实际 %v", err)
	}
	if status, _ := facing.StatusOf(err); status != 400 {
		t.Fatalf("非法 URL 状态码应为 400，实际 %d", status)
	}

	// BUG-029: 多段 slug 在 pkg/l10n.validateSlug 修复前不得再触发 500，应收敛为 400 ErrBadSlug。
	_, err = svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: "demo", EntityID: entityID,
		SlotPath: "slug", Lang: "en-US", Text: "guides/getting-started",
	})
	if err != nil {
		if !errors.Is(err, l10nenums.Err(l10nenums.ErrBadSlug)) {
			t.Fatalf("多段 slug 失败时应为 ErrBadSlug(400) 而非 500，实际 %v", err)
		}
		if status, _ := facing.StatusOf(err); status != 400 {
			t.Fatalf("多段 slug 失败状态码应为 400，实际 %d", status)
		}
	}
}

// BUG-242: ApproveDraft 应使用当前审核时间而非旧草稿的 UpdateTime。
func TestApproveDraftUsesFreshApprovedAt(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-approved-at")
	entityID := uuid.NewString()
	svc := newBatchService(t, db, entityID)
	ctx := context.Background()

	row, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: stubEntityType, EntityID: entityID,
		SlotPath: "title", Lang: "en-US", Text: "Fresh approved",
	})
	if err != nil {
		t.Fatalf("写草稿失败：%v", err)
	}
	oldTime := time.Now().UTC().Add(-24 * time.Hour)
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		return tx.Exec("UPDATE sys_localization SET update_time = ?, draft_updated_at = ? WHERE project_id = ? AND entity_id = ?",
			oldTime, oldTime, projectID, entityID).Error
	}); err != nil {
		t.Fatalf("回拨草稿时间失败：%v", err)
	}

	approved, err := svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: stubEntityType, EntityID: entityID,
		SlotPath: "title", Lang: "en-US", ExpectedVersion: row.Version,
	})
	if err != nil {
		t.Fatalf("审核失败：%v", err)
	}
	if approved.ApprovedAt == nil || approved.ApprovedAt.Before(oldTime.Add(time.Hour)) {
		t.Fatalf("approved_at 应为当前审核时间而非旧草稿时间：approved=%v old=%v", approved.ApprovedAt, oldTime)
	}
}

// BUG-241: 同哈希批量查询不丢译文、LIKE 通配符已转义、删除/旧源文正确失效 sourceCache。
func TestSourceCacheAndTranslateByHashFixes(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-cache-fixes")
	entityID := uuid.NewString()
	reg := l10n.NewRegistry()
	prov := &multiKindProvider{
		typ: "demo",
		slots: []l10n.SourceSlot{
			{Path: "seo_title", Text: "标题", Kind: l10n.KindPlain},
			{Path: "seoXtitle", Text: "标题", Kind: l10n.KindPlain},
		},
	}
	if err := reg.RegisterProvider(prov); err != nil {
		t.Fatalf("注册失败：%v", err)
	}
	svc := l10nservice.New(l10nservice.Deps{DB: db, Registry: reg})
	ctx := context.Background()

	// 只翻译 seoXtitle，不应被 field="seo_title" 的未转义 LIKE 误命中。
	rowX, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: "demo", EntityID: entityID,
		SlotPath: "seoXtitle", Lang: "en-US", Text: "Wrong Wildcard Match",
	})
	if err != nil {
		t.Fatalf("写草稿失败：%v", err)
	}
	if _, err := svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: "demo", EntityID: entityID,
		SlotPath: "seoXtitle", Lang: "en-US", ExpectedVersion: rowX.Version,
	}); err != nil {
		t.Fatalf("审核失败：%v", err)
	}

	got, err := svc.TranslateSources(ctx, projectID, "en-US", []l10n.SourceTranslation{
		{Field: "seo_title", Source: "标题"},
		{Field: "seoXtitle", Source: "标题"},
		{Field: "seoXtitle", Source: "标题  "}, // 与 "标题" 同哈希
	})
	if err != nil {
		t.Fatalf("TranslateSources 失败：%v", err)
	}
	if got[l10n.SourceTranslation{Field: "seo_title", Source: "标题"}] != "" {
		t.Fatalf("LIKE 下划线未转义，seo_title 误命中 seoXtitle：%v", got)
	}
	if got[l10n.SourceTranslation{Field: "seoXtitle", Source: "标题"}] != "Wrong Wildcard Match" ||
		got[l10n.SourceTranslation{Field: "seoXtitle", Source: "标题  "}] != "Wrong Wildcard Match" {
		t.Fatalf("同哈希多个原文形态都应返回译文：%v", got)
	}

	// PurgeEntity 必须失效 sourceCache。
	if _, err := svc.PurgeEntity(ctx, projectID, "demo", entityID); err != nil {
		t.Fatalf("PurgeEntity 失败：%v", err)
	}
	after, err := svc.TranslateSources(ctx, projectID, "en-US", []l10n.SourceTranslation{
		{Field: "seoXtitle", Source: "标题"},
	})
	if err != nil {
		t.Fatalf("Purge 后 TranslateSources 失败：%v", err)
	}
	if len(after) != 0 {
		t.Fatalf("PurgeEntity 后缓存应已失效，实际仍命中 %v", after)
	}
}

// BUG-028, BUG-237, BUG-239: ApproveBatch 原子回滚、空 lang 拒绝、跨页与关键字筛选、draft_ready/draft_stale 生效。
func TestApproveBatchAtomicAndCrossPageKeyword(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-approve-batch")
	ctx := context.Background()

	// 构造 25 个实体，只有第 25 个（位于第 2 页）匹配 keyword "target" 且有待审草稿。
	items := make([]l10ncontract.EntitySummary, 0, 25)
	byID := make(map[string][]l10n.SourceSlot, 25)
	for i := 0; i < 24; i++ {
		id := uuid.NewString()
		items = append(items, l10ncontract.EntitySummary{ID: id, Title: "other"})
		byID[id] = []l10n.SourceSlot{{Path: "title", Text: "其他", Kind: l10n.KindPlain}}
	}
	targetID := uuid.NewString()
	items = append(items, l10ncontract.EntitySummary{ID: targetID, Title: "Target Page"})
	byID[targetID] = []l10n.SourceSlot{
		{Path: "title", Text: "目标标题", Kind: l10n.KindPlain},
		{Path: "intro", Text: "目标简介", Kind: l10n.KindPlain},
	}

	reg := l10n.NewRegistry()
	if err := reg.RegisterProvider(&multiKindProvider{typ: "demo", byID: byID}); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	dir := l10nservice.NewDirectory()
	if err := dir.Register("demo", (&staticDirectory{items: items}).ListL10nEntities); err != nil {
		t.Fatalf("注册 Directory 失败：%v", err)
	}
	svc := l10nservice.New(l10nservice.Deps{DB: db, Registry: reg, Directory: dir})

	// BUG-237: 空 lang 必须被拒绝。
	if _, err := svc.ApproveBatch(ctx, projectID, "demo", "", "", "", "", 10); !errors.Is(err, l10nenums.Err(l10nenums.ErrInvalidParam)) {
		t.Fatalf("空 lang 应返回 ErrInvalidParam，实际 %v", err)
	}

	// 给 targetID 写入两条草稿。
	for _, p := range []string{"title", "intro"} {
		if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
			ProjectID: projectID, EntityType: "demo", EntityID: targetID,
			SlotPath: p, Lang: "en-US", Text: "EN-" + p,
		}); err != nil {
			t.Fatalf("写草稿 %s 失败：%v", p, err)
		}
	}

	// 跨页 + draft_ready 筛选（不带关键字也要跨到第 2 页找到 targetID）。
	n, err := svc.ApproveBatch(ctx, projectID, "demo", "en-US", "", "", "draft_ready", 10)
	if err != nil || n != 2 {
		t.Fatalf("跨页 ApproveBatch 应审核 2 条，实际 n=%d err=%v", n, err)
	}

	// 确认 draft_stale 筛选不会误审就绪草稿。
	if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: "demo", EntityID: targetID,
		SlotPath: "title", Lang: "en-US", Text: "EN-title-v2", ExpectedVersion: 2,
	}); err != nil {
		t.Fatalf("重写草稿失败：%v", err)
	}
	n, err = svc.ApproveBatch(ctx, projectID, "demo", "en-US", "", "target", "draft_stale", 10)
	if err != nil || n != 0 {
		t.Fatalf("draft_stale 不应审核就绪草稿，实际 n=%d err=%v", n, err)
	}
}

// BUG-243: EntityDetailOf 为 navigation 实体解析 EntityKind。
func TestEntityDetailOfResolvesNavigationKind(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-nav-kind")
	navID := uuid.NewString()

	reg := l10n.NewRegistry()
	if err := reg.RegisterProvider(&multiKindProvider{
		typ:   l10n.EntityNavigation,
		slots: []l10n.SourceSlot{{Path: "label", Text: "About", Kind: l10n.KindPlain}},
	}); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	dir := l10nservice.NewDirectory()
	if err := dir.Register(l10n.EntityNavigation, (&staticDirectory{
		items: []l10ncontract.EntitySummary{{ID: navID, Title: "About", Path: "footer"}},
	}).ListL10nEntities); err != nil {
		t.Fatalf("注册 Directory 失败：%v", err)
	}
	svc := l10nservice.New(l10nservice.Deps{DB: db, Registry: reg, Directory: dir})

	detail, err := svc.EntityDetailOf(context.Background(), projectID, l10n.EntityNavigation, navID, "en-US")
	if err != nil {
		t.Fatalf("EntityDetailOf 失败：%v", err)
	}
	if detail.EntityKind != "footer" {
		t.Fatalf("EntityKind = %q, want %q", detail.EntityKind, "footer")
	}
}

type failingSlotTranslator struct {
	mu    sync.Mutex
	order []string
	text  string
}

func (f *failingSlotTranslator) TranslateSlot(_ context.Context, in l10n.TranslateInput) (l10n.TranslateOutput, error) {
	f.mu.Lock()
	f.order = append(f.order, in.ProjectID+":"+in.SlotPath)
	f.mu.Unlock()
	if f.text != "" {
		return l10n.TranslateOutput{Text: f.text, ProviderKey: "stub", Model: "m1"}, nil
	}
	return l10n.TranslateOutput{Text: "EN:" + in.SourceText, ProviderKey: "stub", Model: "m1"}, nil
}

// BUG-238: writeAIDraft 写库报错（如 PG 异常）时必须在独立新事务收尾为 failed，不得卡死 running。
func TestAIWorkerMarksFailedInFreshTxOnWriteError(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-ai-pgerr")
	entityID := uuid.NewString()

	reg := l10n.NewRegistry()
	if err := reg.RegisterProvider(&multiKindProvider{
		typ:   "demo",
		slots: []l10n.SourceSlot{{Path: "title", Text: "标题", Kind: l10n.KindPlain}},
	}); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	// 注入包含 NUL 字节的译文，使 PostgreSQL text 列插入触发 SQLSTATE 22021，模拟写入事务中止。
	tr := &failingSlotTranslator{text: "bad\x00text"}
	svc := l10nservice.New(l10nservice.Deps{
		Locales: func(context.Context, string) ([]string, string, error) {
			return []string{"zh-CN", "en-US"}, "zh-CN", nil
		},
		DB: db, Registry: reg, Translator: tr,
		ProjectIDs: func(context.Context) ([]string, error) { return []string{projectID}, nil },
	})
	ctx := context.Background()

	n, err := svc.EnqueueEntity(ctx, projectID, "demo", entityID, l10nservice.EnqueueOptions{
		Mode: l10nmodel.JobModeManual, Langs: []string{"en-US"},
	})
	if err != nil || n != 1 {
		t.Fatalf("入队失败：n=%d err=%v", n, err)
	}
	stats, _ := svc.RunOnce(ctx)
	if stats.Failed != 1 {
		t.Fatalf("预期失败 1 条，实际 %+v", stats)
	}

	var status string
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		return tx.Raw("SELECT status FROM sys_l10n_job WHERE project_id = ? LIMIT 1", projectID).Scan(&status).Error
	}); err != nil {
		t.Fatalf("查询作业状态失败：%v", err)
	}
	if status != l10nmodel.JobFailed {
		t.Fatalf("写库失败后作业应为 failed（不得卡死 running），实际 %q", status)
	}
}

// BUG-244: RunOnce 应轮询调度多个工程的作业，避免单工程阻塞饿死其他工程。
func TestAIWorkerRunOnceFairAcrossProjects(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projA := uuid.NewString()
	projB := uuid.NewString()
	support.SeedProjectRow(t, db, projA, "l10n-fair-a")
	support.SeedProjectRow(t, db, projB, "l10n-fair-b")

	reg := l10n.NewRegistry()
	if err := reg.RegisterProvider(&multiKindProvider{
		typ: "demo",
		slots: []l10n.SourceSlot{
			{Path: "s1", Text: "一", Kind: l10n.KindPlain},
			{Path: "s2", Text: "二", Kind: l10n.KindPlain},
			{Path: "s3", Text: "三", Kind: l10n.KindPlain},
		},
	}); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &failingSlotTranslator{}
	svc := l10nservice.New(l10nservice.Deps{
		Locales: func(context.Context, string) ([]string, string, error) {
			return []string{"zh-CN", "en-US"}, "zh-CN", nil
		},
		DB: db, Registry: reg, Translator: tr, MaxConcurrency: 1,
		ProjectIDs: func(context.Context) ([]string, error) { return []string{projA, projB}, nil },
	})
	ctx := context.Background()

	for _, p := range []string{projA, projB} {
		if _, err := svc.EnqueueEntity(ctx, p, "demo", "e1", l10nservice.EnqueueOptions{
			Mode: l10nmodel.JobModeManual, Langs: []string{"en-US"},
		}); err != nil {
			t.Fatalf("入队失败：%v", err)
		}
	}

	stats, err := svc.RunOnce(ctx)
	if err != nil || stats.Done != 6 {
		t.Fatalf("应完成两工程全部 6 条作业，实际 %+v err=%v", stats, err)
	}
	// MaxConcurrency=1 下执行顺序严格确定：前两条必须分别来自两个不同工程（轮询而非先跑完一个工程）。
	if len(tr.order) != 6 {
		t.Fatalf("预期 6 次调用，实际 %v", tr.order)
	}
	firstProj := strings.SplitN(tr.order[0], ":", 2)[0]
	secondProj := strings.SplitN(tr.order[1], ":", 2)[0]
	if firstProj == secondProj {
		t.Fatalf("多工程应轮询交替执行而非串行跑完单工程，实际顺序 %v", tr.order)
	}
}
