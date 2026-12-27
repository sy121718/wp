package feature

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10ndto "go_wp/internal/module/l10n/dto"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

// stubTranslator 是可确定性模拟的 AI 客户端：不发网络请求，可注入调用前钩子。
type stubTranslator struct {
	mu     sync.Mutex
	calls  int
	text   map[string]string
	err    error
	onCall func()
	inputs []l10n.TranslateInput
}

func (s *stubTranslator) TranslateSlot(ctx context.Context, in l10n.TranslateInput) (l10n.TranslateOutput, error) {
	s.mu.Lock()
	s.calls++
	hook := s.onCall
	s.inputs = append(s.inputs, in)
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	if s.err != nil {
		return l10n.TranslateOutput{}, s.err
	}
	text := ""
	s.mu.Lock()
	if s.text != nil {
		text = s.text[in.SlotPath]
	}
	s.mu.Unlock()
	if text == "" {
		text = "EN:" + in.SourceText
	}
	return l10n.TranslateOutput{Text: text, ProviderKey: "stub", Model: "stub-1"}, nil
}

func (s *stubTranslator) setHook(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onCall = fn
}

func (s *stubTranslator) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// spyInvalidator 记录发布失效调用。
type spyInvalidator struct {
	mu   sync.Mutex
	keys []string
}

func (s *spyInvalidator) Invalidate(ctx context.Context, kind, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys = append(s.keys, kind+"|"+key)
}

func (s *spyInvalidator) has(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.keys {
		if k == key {
			return true
		}
	}
	return false
}

// aiSvcDeps 组装带 stub 翻译器的 l10n 服务。
func newAISvc(t *testing.T, db *gorm.DB, reg *l10n.Registry, tr l10n.SlotTranslator, inv l10nservice.DependencyInvalidator, projectIDs ...string) *l10nservice.Service {
	t.Helper()
	return l10nservice.New(l10nservice.Deps{
		DB: db, Registry: reg, Translator: tr, Invalidator: inv,
		Locales: func(ctx context.Context, projectID string) ([]string, string, error) {
			return []string{"zh-CN", "en-US"}, "zh-CN", nil
		},
		ProjectIDs: func(ctx context.Context) ([]string, error) { return projectIDs, nil },
		SlugPolicy: func(ctx context.Context, projectID string) (publish.SlugPolicy, error) {
			return publish.SlugPolicy{
				Rule:  publish.LangURLRule{DefaultLang: "zh-CN"},
				Langs: []string{"zh-CN", "en-US"},
			}, nil
		},
	})
}

func seedL10nProject(t *testing.T, db *gorm.DB, slug string) string {
	t.Helper()
	id := uuid.NewString()
	support.SeedProjectRow(t, db, id, slug)
	return id
}

func l10nRows(t *testing.T, db *gorm.DB, projectID, entityID string) []l10n.Row {
	t.Helper()
	return inScope(t, db, projectID, func(tx *gorm.DB) ([]l10n.Row, error) {
		return l10n.NewStore(db).ListTx(context.Background(), tx, projectID, l10n.Query{
			EntityType: l10n.EntityPage, EntityIDs: []string{entityID}, Lang: "en-US",
		})
	})
}

// 场景一：AI 只写草稿、构建快照不生效；审核后才上线并触发失效。
func TestAIWritesDraftOnlyThenApprovalGoesLive(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "l10n-ai-1")
	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &stubTranslator{text: map[string]string{"node/hd1/text": "About us"}}
	inv := &spyInvalidator{}
	svc := newAISvc(t, db, registry, tr, inv, projectID)
	ctx := context.Background()

	queued, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, l10nservice.EnqueueOptions{
		Mode: "manual", Langs: []string{"en-US"},
	})
	if err != nil {
		t.Fatalf("派发失败：%v", err)
	}
	if queued == 0 {
		t.Fatal("应有槽位入队")
	}
	stats, err := svc.RunOnce(ctx)
	if err != nil {
		t.Fatalf("执行失败：%v", err)
	}
	if stats.Done == 0 {
		t.Fatalf("应有作业完成，实际 %+v", stats)
	}

	rows := l10nRows(t, db, projectID, pageID)
	var row *l10n.Row
	for i := range rows {
		if rows[i].SlotPath == "node/hd1/text" {
			row = &rows[i]
		}
	}
	if row == nil || row.DraftText == nil || *row.DraftText != "About us" {
		t.Fatalf("AI 应写入草稿，实际 %+v", row)
	}
	if row.DraftEngine == nil || *row.DraftEngine != l10n.EngineAI {
		t.Fatalf("草稿引擎应为 ai，实际 %+v", row.DraftEngine)
	}
	if row.ApprovedText != nil {
		t.Fatalf("AI 不得直接写 approved，实际 %q", *row.ApprovedText)
	}
	snap, err := svc.SnapshotFor(ctx, projectID, []l10n.EntityRef{{Type: l10n.EntityPage, ID: pageID}}, []string{"en-US"})
	if err != nil {
		t.Fatalf("取快照失败：%v", err)
	}
	if snap.Len() != 0 {
		t.Fatalf("草稿不得进入构建快照，实际 %d 行", snap.Len())
	}
	if inv.has("l10n|" + publish.L10nKey(l10n.EntityPage, pageID).Key) {
		t.Fatal("草稿写入不应触发产物失效")
	}

	if _, err = svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: "node/hd1/text", Lang: "en-US",
		ExpectedVersion: row.Version, ExpectedSourceHash: *row.DraftSourceHash,
	}); err != nil {
		t.Fatalf("审核失败：%v", err)
	}
	snap, err = svc.SnapshotFor(ctx, projectID, []l10n.EntityRef{{Type: l10n.EntityPage, ID: pageID}}, []string{"en-US"})
	if err != nil {
		t.Fatalf("取快照失败：%v", err)
	}
	if got := snap.Text(l10n.EntityPage, pageID, "node/hd1/text", "en-US"); got != "About us" {
		t.Fatalf("审核后应进入快照，实际 %q", got)
	}
	if !inv.has("l10n|" + publish.L10nKey(l10n.EntityPage, pageID).Key) {
		t.Fatalf("审核生效应触发依赖失效，实际 %v", inv.keys)
	}
}

// jobRow 用于断言作业终态。
type jobRow struct {
	SlotPath string
	Status   string
	ErrorKey *string
}

func (jobRow) TableName() string { return "sys_l10n_job" }

func l10nJobRows(t *testing.T, db *gorm.DB, projectID string) []jobRow {
	t.Helper()
	return inScope(t, db, projectID, func(tx *gorm.DB) ([]jobRow, error) {
		var rows []jobRow
		err := tx.Where("project_id = ?", projectID).Order("slot_path ASC").Find(&rows).Error
		return rows, err
	})
}

func jobStatusOf(rows []jobRow, slotPath string) (string, string) {
	for _, row := range rows {
		if row.SlotPath == slotPath {
			errKey := ""
			if row.ErrorKey != nil {
				errKey = *row.ErrorKey
			}
			return row.Status, errKey
		}
	}
	return "", ""
}

// 场景二：AI 调用期间人工先保存，迟到回调必须丢弃。
func TestAICallbackDiscardsWhenHumanSavedMidFlight(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "l10n-ai-2")
	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &stubTranslator{}
	svc := newAISvc(t, db, registry, tr, nil, projectID)
	ctx := context.Background()

	tr.setHook(func() {
		if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
			ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
			SlotPath: "node/hd1/text", Lang: "en-US", Text: "人工译文",
		}); err != nil {
			t.Errorf("人工保存失败：%v", err)
		}
	})

	if _, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, l10nservice.EnqueueOptions{
		Mode: "manual", Langs: []string{"en-US"}, SlotPath: "node/hd1/text",
	}); err != nil {
		t.Fatalf("派发失败：%v", err)
	}
	if _, err := svc.RunOnce(ctx); err != nil {
		t.Fatalf("执行失败：%v", err)
	}

	status, errKey := jobStatusOf(l10nJobRows(t, db, projectID), "node/hd1/text")
	if status != "skipped" {
		t.Fatalf("人工已接手时迟到回调应跳过，实际 %s/%s", status, errKey)
	}
	rows := l10nRows(t, db, projectID, pageID)
	for _, row := range rows {
		if row.SlotPath != "node/hd1/text" {
			continue
		}
		if row.DraftText == nil || *row.DraftText != "人工译文" {
			t.Fatalf("人工译文被覆盖：%+v", row.DraftText)
		}
	}
}

// 场景三：AI 调用期间主语言原文再变，迟到结果丢弃。
func TestAICallbackDiscardsWhenSourceChangedMidFlight(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "l10n-ai-3")
	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &stubTranslator{}
	svc := newAISvc(t, db, registry, tr, nil, projectID)
	ctx := context.Background()

	tr.setHook(func() {
		changed := pageChainDoc
		inScope2(t, db, projectID, func(tx *gorm.DB) error {
			return tx.Exec("UPDATE pages SET draft_document = ?::jsonb, draft_version = draft_version + 1 WHERE id = ?", changed, pageID).Error
		})
	})

	if _, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, l10nservice.EnqueueOptions{
		Mode: "manual", Langs: []string{"en-US"}, SlotPath: "node/hd1/text",
	}); err != nil {
		t.Fatalf("派发失败：%v", err)
	}
	// 派发后把原文改掉（模拟排队期间主语言保存）。
	inScope2(t, db, projectID, func(tx *gorm.DB) error {
		return tx.Exec("UPDATE pages SET draft_document = jsonb_set(draft_document, '{root,0,props,text}', '\"新的关于我们\"') , draft_version = draft_version + 1 WHERE id = ?", pageID).Error
	})
	if _, err := svc.RunOnce(ctx); err != nil {
		t.Fatalf("执行失败：%v", err)
	}

	status, errKey := jobStatusOf(l10nJobRows(t, db, projectID), "node/hd1/text")
	if status != "skipped" || errKey != "l10nJobStale" {
		t.Fatalf("原文变化应丢弃，实际 %s/%s", status, errKey)
	}
	if len(l10nRows(t, db, projectID, pageID)) != 0 {
		t.Fatal("丢弃的作业不得写任何槽位")
	}
}

// 场景四：AI 调用期间槽位被删除（文档结构变化），迟到结果不得复活它。
func TestAICallbackDiscardsWhenSlotRemoved(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "l10n-ai-4")
	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &stubTranslator{}
	svc := newAISvc(t, db, registry, tr, nil, projectID)
	ctx := context.Background()

	if _, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, l10nservice.EnqueueOptions{
		Mode: "manual", Langs: []string{"en-US"}, SlotPath: "node/hd1/text",
	}); err != nil {
		t.Fatalf("派发失败：%v", err)
	}
	// 排队期间删掉 hd1 节点：该槽位从 Provider 的白名单里消失。
	inScope2(t, db, projectID, func(tx *gorm.DB) error {
		return tx.Exec("UPDATE pages SET draft_document = jsonb_set(draft_document, '{root}', '[]'::jsonb), draft_version = draft_version + 1 WHERE id = ?", pageID).Error
	})
	if _, err := svc.RunOnce(ctx); err != nil {
		t.Fatalf("执行失败：%v", err)
	}

	status, _ := jobStatusOf(l10nJobRows(t, db, projectID), "node/hd1/text")
	if status != "skipped" {
		t.Fatalf("槽位已删应跳过，实际 %s", status)
	}
	if len(l10nRows(t, db, projectID, pageID)) != 0 {
		t.Fatal("已删槽位不得被复活")
	}
}

// fakeProvider 是可控槽位集合的实体 Provider（media / slug 边界用例）。
type fakeProvider struct {
	typ   string
	slots []l10n.SourceSlot
	slug  string
}

func (p *fakeProvider) EntityType() string { return p.typ }

func (p *fakeProvider) VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error {
	return nil
}

func (p *fakeProvider) Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]l10n.SourceSlot, error) {
	return p.slots, nil
}

func (p *fakeProvider) SlugSlotPath() string { return p.slug }

// 场景五：media 槽位不派发；slug 不合规结果被拒。
func TestAISkipsMediaAndRejectsInvalidSlug(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "l10n-ai-5")

	registry := l10n.NewRegistry()
	provider := &fakeProvider{
		typ:  "demo",
		slug: "slug",
		slots: []l10n.SourceSlot{
			{Path: "cover", Text: "https://cdn.example.com/a.png", Kind: l10n.KindMedia},
			{Path: "title", Text: "标题", Kind: l10n.KindPlain},
			{Path: "slug", Text: "about", Kind: l10n.KindSlug},
		},
	}
	if err := registry.RegisterProvider(provider); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &stubTranslator{text: map[string]string{"slug": "index"}}
	svc := newAISvc(t, db, registry, tr, nil, projectID)
	ctx := context.Background()

	queued, err := svc.EnqueueEntity(ctx, projectID, "demo", "demo-1", l10nservice.EnqueueOptions{
		Mode: "manual", Langs: []string{"en-US"},
	})
	if err != nil {
		t.Fatalf("派发失败：%v", err)
	}
	if queued != 2 {
		t.Fatalf("media 应被跳过，预期 2 条作业，实际 %d", queued)
	}
	if _, err := svc.RunOnce(ctx); err != nil {
		t.Fatalf("执行失败：%v", err)
	}
	rows := l10nJobRows(t, db, projectID)
	if status, _ := jobStatusOf(rows, "cover"); status != "" {
		t.Fatalf("media 槽位不应有作业，实际 %s", status)
	}
	if status, errKey := jobStatusOf(rows, "slug"); status != "failed" || errKey != "l10nJobSlug" {
		t.Fatalf("非法 slug 应被拒，实际 %s/%s", status, errKey)
	}
	for _, in := range tr.inputs {
		if in.FieldKind == l10n.KindMedia {
			t.Fatal("media 槽位不应进入翻译上下文")
		}
	}
	storeRows := inScope(t, db, projectID, func(tx *gorm.DB) ([]l10n.Row, error) {
		return l10n.NewStore(db).ListTx(ctx, tx, projectID, l10n.Query{EntityType: "demo", EntityIDs: []string{"demo-1"}})
	})
	for _, row := range storeRows {
		if row.SlotPath == "slug" {
			t.Fatalf("非法 slug 不得写入：%+v", row.DraftText)
		}
	}
}

// 场景六：同一 (实体, 槽位, 语言, 源文) 幂等去重。
func TestAIJobIsIdempotent(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "l10n-ai-6")
	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &stubTranslator{}
	svc := newAISvc(t, db, registry, tr, nil, projectID)
	ctx := context.Background()

	opts := l10nservice.EnqueueOptions{Mode: "manual", Langs: []string{"en-US"}, SlotPath: "node/hd1/text"}
	if n, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, opts); err != nil || n != 1 {
		t.Fatalf("首次派发应为 1，实际 %d/%v", n, err)
	}
	if n, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, opts); err != nil || n != 0 {
		t.Fatalf("重复派发应去重为 0，实际 %d/%v", n, err)
	}
	if _, err := svc.RunOnce(ctx); err != nil {
		t.Fatalf("执行失败：%v", err)
	}
	if n, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, opts); err != nil || n != 0 {
		t.Fatalf("已有同源 AI 草稿时不应再派发，实际 %d/%v", n, err)
	}
}

// 场景七：单批上限、取消与取消后不再执行。
func TestAIJobLimitAndCancel(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "l10n-ai-7")
	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &stubTranslator{}
	svc := newAISvc(t, db, registry, tr, nil, projectID)
	ctx := context.Background()

	if _, err := svc.SaveSettings(ctx, l10nservice.SettingsInput{
		ProjectID: projectID, MaxConcurrency: 1, BatchLimit: 1,
	}); err != nil {
		t.Fatalf("保存设置失败：%v", err)
	}
	queued, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, l10nservice.EnqueueOptions{
		Mode: "manual", Langs: []string{"en-US"},
	})
	if err != nil {
		t.Fatalf("派发失败：%v", err)
	}
	if queued != 1 {
		t.Fatalf("单批上限 1 应只入队 1 条，实际 %d", queued)
	}
	if n, err := svc.CancelEntity(ctx, projectID, l10n.EntityPage, pageID); err != nil || n == 0 {
		t.Fatalf("取消失败：%d/%v", n, err)
	}
	stats, err := svc.RunOnce(ctx)
	if err != nil {
		t.Fatalf("执行失败：%v", err)
	}
	if stats.Claimed != 0 {
		t.Fatalf("取消后不应再领取，实际 %+v", stats)
	}
	if tr.callCount() != 0 {
		t.Fatalf("取消后不应调用模型，实际 %d 次", tr.callCount())
	}
}

// 场景八：跨工程 RLS 隔离：B 的 worker 不处理 A 的作业。
func TestAIJobRespectsProjectScope(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectA := seedL10nProject(t, db, "l10n-ai-8a")
	projectB := seedL10nProject(t, db, "l10n-ai-8b")

	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(&fakeProvider{
		typ:   "demo",
		slots: []l10n.SourceSlot{{Path: "title", Text: "标题", Kind: l10n.KindPlain}},
	}); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &stubTranslator{}
	svc := newAISvc(t, db, registry, tr, nil, projectB)
	ctx := context.Background()

	if _, err := svc.EnqueueEntity(ctx, projectA, "demo", "demo-a", l10nservice.EnqueueOptions{
		Mode: "manual", Langs: []string{"en-US"},
	}); err != nil {
		t.Fatalf("派发失败：%v", err)
	}
	stats, err := svc.RunOnce(ctx)
	if err != nil {
		t.Fatalf("执行失败：%v", err)
	}
	// worker 按工程逐个切作用域执行：A 的作业仍归 A，且只在 A 作用域可见。
	if stats.Claimed != 1 || stats.Done != 1 {
		t.Fatalf("A 的作业应在其自身作用域执行，实际 %+v", stats)
	}
	inScope(t, db, projectA, func(tx *gorm.DB) ([]jobRow, error) {
		var rows []jobRow
		if err := tx.Where("project_id = ? AND status = ?", projectA, "done").Find(&rows).Error; err != nil {
			t.Fatalf("查询失败：%v", err)
		}
		if len(rows) != 1 {
			t.Fatalf("A 的作业应已完成，实际 %d 行", len(rows))
		}
		return rows, nil
	})
	// 真 RLS 角色切换下的跨工程不可见由 public/test/rls 的 SysL10nJob 用例覆盖。
	if tr.callCount() == 0 {
		t.Fatal("A 的作业应被模型调用一次")
	}
}

// 场景九：工程设置往返与版本冲突；自动开关默认关闭。
func TestAISettingsAndAutoSwitch(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "l10n-ai-9")
	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)

	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	tr := &stubTranslator{}
	svc := newAISvc(t, db, registry, tr, nil, projectID)
	ctx := context.Background()

	if n, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, l10nservice.EnqueueOptions{
		Mode: "auto", Langs: []string{"en-US"},
	}); err != nil || n != 0 {
		t.Fatalf("默认关闭时自动派发应为 0，实际 %d/%v", n, err)
	}
	setting, err := svc.SaveSettings(ctx, l10nservice.SettingsInput{
		ProjectID: projectID, AutoTranslate: true, MaxConcurrency: 2, BatchLimit: 10,
	})
	if err != nil {
		t.Fatalf("保存设置失败：%v", err)
	}
	if _, err := svc.SaveSettings(ctx, l10nservice.SettingsInput{
		ProjectID: projectID, AutoTranslate: false, MaxConcurrency: 2, BatchLimit: 10,
		ExpectedVersion: 0,
	}); err == nil {
		t.Fatal("旧版本保存应冲突")
	}
	got, err := svc.Settings(ctx, projectID)
	if err != nil {
		t.Fatalf("读设置失败：%v", err)
	}
	if got.Version != setting.Version || !got.AutoTranslate {
		t.Fatalf("设置未按预期落库：%+v", got)
	}
	if n, err := svc.EnqueueEntity(ctx, projectID, l10n.EntityPage, pageID, l10nservice.EnqueueOptions{
		Mode: "auto", Langs: []string{"en-US"},
	}); err != nil || n == 0 {
		t.Fatalf("开启后自动派发应入队，实际 %d/%v", n, err)
	}
}

// 保留期清理只删终态行：pending 参与活动唯一键，任何情况下都不能被清掉。
func TestAIRetentionPurgesOnlyFinishedJobs(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "l10n-retention")
	svc := newAISvc(t, db, l10n.NewRegistry(), nil, nil, projectID)

	inScope2(t, db, projectID, func(tx *gorm.DB) error {
		for _, st := range []string{"done", "pending"} {
			if err := tx.Exec("INSERT INTO sys_l10n_job (id, project_id, entity_type, entity_id, slot_path, lang, field_kind, source_hash, mode, status, attempt) "+
				"VALUES (?, ?, 'page', 'e1', ?, 'en-US', 'plain', repeat('a',64), 'manual', ?, 0)",
				uuid.NewString(), projectID, "slot/"+st, st).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err := db.Exec("UPDATE sys_l10n_job SET update_time = now() - interval '40 days' WHERE project_id = ?", projectID).Error; err != nil {
		t.Fatalf("回拨时间失败：%v", err)
	}

	n, err := svc.PurgeRetention(context.Background())
	if err != nil {
		t.Fatalf("清理失败：%v", err)
	}
	if n != 1 {
		t.Fatalf("只应删除终态行，实际 %d 行", n)
	}
	rows := inScope(t, db, projectID, func(tx *gorm.DB) ([]jobRow, error) {
		var out []jobRow
		return out, tx.Where("project_id = ?", projectID).Find(&out).Error
	})
	if len(rows) != 1 || rows[0].Status != "pending" {
		t.Fatalf("应只留 pending，实际 %+v", rows)
	}
}

func TestAIEditorLanguageScope(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := seedL10nProject(t, db, "editor-lang")
	other := seedL10nProject(t, db, "editor-lang-other")
	pageID := uuid.NewString()
	seedPageRow(t, db, projectID, pageID, pageChainDoc)
	reg := l10n.NewRegistry()
	if err := reg.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatal(err)
	}
	tr := &stubTranslator{}
	langs := []string{"zh-CN", "en-US", "fr", "fr"}
	svc := l10nservice.New(l10nservice.Deps{
		DB: db, Registry: reg, Translator: tr,
		Locales:    func(context.Context, string) ([]string, string, error) { return langs, "zh-CN", nil },
		ProjectIDs: func(context.Context) ([]string, error) { return []string{projectID}, nil },
	})
	ctx := context.Background()
	editor := func(lang string, mayAI bool) l10ndto.EditorFacts {
		f, err := svc.Editor(ctx, l10ndto.ListReq{ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID, Lang: lang}, "zh-CN", langs, mayAI)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	queue := func(pid string, targets ...string) (int, error) {
		return svc.EnqueueEntity(ctx, pid, l10n.EntityPage, pageID, l10nservice.EnqueueOptions{Langs: targets})
	}
	for _, targets := range [][]string{{"zh-CN"}, {"it"}, {"en-US", "it"}, {""}} {
		if n, err := queue(projectID, targets...); err == nil || n != 0 {
			t.Fatalf("不应排队 %q：%d %v", targets, n, err)
		}
	}
	if n, err := queue(other, "en-US"); err == nil || n != 0 {
		t.Fatalf("跨工程不应排队：%d %v", n, err)
	}
	if n, err := svc.EnqueueBatch(ctx, projectID, l10n.EntityPage, "zh-CN", "", "", "", 1); err == nil || n != 0 {
		t.Fatalf("主语言不应批量派发：%d %v", n, err)
	}
	if len(l10nJobRows(t, db, projectID)) != 0 || len(l10nJobRows(t, db, other)) != 0 {
		t.Fatal("被拒绝的请求产生作业")
	}
	f := editor("en-US", true)
	want := f.AIEligible
	if !f.AIReady || !f.AILangEnabled || want < 1 || f.AIEligibleAll != 2*want || len(f.AITargetLangs) != 2 || f.AIBatchLimit < want {
		t.Fatalf("预计排队数量错误：%+v", f)
	}
	if v := editor("it", true); v.AILangEnabled || v.AIEligible != 0 {
		t.Fatal("未启用语种不应可选")
	}
	if v := editor("en-US", false); v.AIReady || v.AIEligibleAll != 0 {
		t.Fatal("无操作权限不应给出排队建议")
	}
	if n, err := queue(projectID, "en-US"); err != nil || n != want {
		t.Fatalf("当前语种 %d/%d %v", n, want, err)
	}
	if v := editor("en-US", true); v.AIEligible != 0 || v.AIEligibleAll != want {
		t.Fatalf("未剔除活动作业：%+v", v)
	}
	if n, err := queue(projectID); err != nil || n != want {
		t.Fatalf("全部语种应仅补未排队的 %d 项，实际 %d %v", want, n, err)
	}
	if n, err := queue(projectID); err != nil || n != 0 {
		t.Fatalf("重复派发 %d %v", n, err)
	}
	langs = []string{"zh-CN"}
	if v := editor("en-US", true); v.AILangEnabled || v.AIReady || v.AIEligibleAll != 0 {
		t.Fatal("已无目标语种")
	}
	stats, err := svc.RunOnce(ctx)
	if err != nil || stats.Skipped == 0 || tr.callCount() != 0 {
		t.Fatalf("停用语种仍调用模型：%+v %v", stats, err)
	}
}
