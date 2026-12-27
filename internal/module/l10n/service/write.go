package l10nservice

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	l10ndto "go_wp/internal/module/l10n/dto"
	l10nenums "go_wp/internal/module/l10n/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
)

// batchRowDetail 生成批量写入失败的受控定位明细（第几条 / 槽位 / 语种）。
func batchRowDetail(index int, path, lang string) string {
	return i18n.ErrorDetail(l10nenums.DetailBatchRow,
		"index", strconv.Itoa(index), "slot", path, "lang", lang)
}

// mapWriteError 把存储层哨兵与未预期写错误收敛为词库错误；业务错误原样透传。
// 500 写失败只把内部细节记日志，不交给前端。
func mapWriteError(err error) error {
	if err == nil {
		return nil
	}
	if facing.IsBusinessError(err) {
		return err
	}
	switch {
	case errors.Is(err, l10n.ErrConflict):
		return l10nenums.Err(l10nenums.ErrConflict)
	case errors.Is(err, l10n.ErrNotFound):
		return l10nenums.Err(l10nenums.ErrNotFound)
	case errors.Is(err, l10n.ErrInvalidKey):
		return l10nenums.Err(l10nenums.ErrInvalidParam)
	}
	logger.Scene("l10n").Error(err, "localization write failed")
	return l10nenums.Err(l10nenums.ErrWriteFail)
}

// DraftInput 是一次草稿写入（人工、AI、导入共用）。
type DraftInput struct {
	ProjectID  string
	EntityType string
	EntityID   string
	SlotPath   string
	Lang       string
	Text       string
	Engine     string
	JobID      string

	// ExpectedVersion 为 0 表示新槽位；非 0 时必须与库内版本一致。
	ExpectedVersion int64
	// ExpectedSourceHash 非空时要求与库内草稿源哈希一致（AI 迟到回调防覆盖）。
	ExpectedSourceHash string
	// AllowOverwrite 为 true 时（仅导入等显式覆盖场景）允许在已有槽位上以当前库内版本写入草稿，
	// 仍受 AI 不覆盖人工草稿的保护约束。
	AllowOverwrite bool
}

// ApproveInput 是审核通过动作，版本与草稿源哈希都必须匹配。
type ApproveInput struct {
	ProjectID          string
	EntityType         string
	EntityID           string
	SlotPath           string
	Lang               string
	ExpectedVersion    int64
	ExpectedSourceHash string
}

// 批量落定的两种目标：只存草稿 / 存草稿并生效。
const (
	BatchModeDraft   = "draft"
	BatchModeApprove = "approve"
)

// SaveDraft 在同一 RLS 事务内校验实体归属与槽位白名单后写入草稿。
// 主语言原文永远取自 Provider，不采信调用方传入的源文本。
func (s *Service) SaveDraft(ctx context.Context, in DraftInput) (l10n.Row, error) {
	row, err := rls.InProjectScopeTx(ctx, s.db, in.ProjectID, func(tx *gorm.DB) (l10n.Row, error) {
		return s.saveDraftTx(ctx, tx, in)
	})
	if err != nil {
		return l10n.Row{}, mapWriteError(err)
	}
	return row, nil
}

// SaveDrafts 在一个 RLS 事务内批量写草稿：全成或全败，不返回逐条回执。
//
// 批量要么全成要么全败：任一条失败整批回滚，written 恒为 0，错误里带可定位槽位
// （第几条 + SlotPath + Lang），调用方重试不会撞上半批已提交的重复槽位。
func (s *Service) SaveDrafts(ctx context.Context, ins []DraftInput) (int, error) {
	if len(ins) == 0 {
		return 0, nil
	}
	// 事务只绑一个工程作用域：跨工程批量一律打回，绝不按第一条的作用域去写别人的行。
	projectID := ins[0].ProjectID
	written, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (int, error) {
		for i, in := range ins {
			if in.ProjectID != projectID {
				return 0, fmt.Errorf("%w: %s", l10nenums.Err(l10nenums.ErrBatchScope),
					batchRowDetail(i+1, in.SlotPath, in.Lang))
			}
			if _, err := s.saveDraftTx(ctx, tx, in); err != nil {
				return 0, fmt.Errorf("%w: %s", err, batchRowDetail(i+1, in.SlotPath, in.Lang))
			}
		}
		return len(ins), nil
	})
	if err != nil {
		return 0, mapWriteError(err)
	}
	return written, nil
}

// SaveBatch 在一个 RLS 事务内落定一整屏槽位：draft 只写草稿，approve 写草稿并生效。
//
// 空文本且库内既无草稿也无生效译文的槽位直接跳过（不清空、不报错）：
// 「没填的槽位」不是「要求清空」的指令，批量保存不该顺手删掉别人已审的译文。
// 任一条失败整批回滚，错误里带可定位槽位与条号。
func (s *Service) SaveBatch(ctx context.Context, in *l10ndto.BatchSaveReq) (int, error) {
	if len(in.Paths) == 0 {
		return 0, nil
	}
	written, err := rls.InProjectScopeTx(ctx, s.db, in.ProjectID, func(tx *gorm.DB) (int, error) {
		done := 0
		for i, path := range in.Paths {
			text := in.TextAt(i)
			version := in.VersionAt(i)
			slot, _, rerr := s.resolveSlotTx(ctx, tx, in.ProjectID, in.EntityType, in.EntityID, path, in.Lang)
			if rerr != nil {
				return 0, fmt.Errorf("%w: %s", rerr, batchRowDetail(i+1, path, in.Lang))
			}
			existing, gerr := s.model.Store().GetTx(ctx, tx, in.ProjectID, slot)
			if gerr != nil && !errors.Is(gerr, l10n.ErrNotFound) {
				return 0, fmt.Errorf("%w: %s", gerr, batchRowDetail(i+1, path, in.Lang))
			}
			hasText := strings.TrimSpace(text) != ""
			hasStored := gerr == nil && (existing.DraftText != nil || existing.ApprovedText != nil)
			if !hasText && !hasStored {
				continue
			}
			draft, derr := s.saveDraftTx(ctx, tx, DraftInput{
				ProjectID: in.ProjectID, EntityType: in.EntityType, EntityID: in.EntityID,
				SlotPath: path, Lang: in.Lang, Text: text, ExpectedVersion: version,
			})
			if derr != nil {
				return 0, fmt.Errorf("%w: %s", derr, batchRowDetail(i+1, path, in.Lang))
			}
			if in.Mode == BatchModeApprove {
				if _, aerr := s.approveDraftTx(ctx, tx, ApproveInput{
					ProjectID: in.ProjectID, EntityType: in.EntityType, EntityID: in.EntityID,
					SlotPath: path, Lang: in.Lang, ExpectedVersion: draft.Version,
				}); aerr != nil {
					return 0, fmt.Errorf("%w: %s", aerr, batchRowDetail(i+1, path, in.Lang))
				}
			}
			done++
		}
		return done, nil
	})
	if err != nil {
		return 0, mapWriteError(err)
	}
	if in.Mode == BatchModeApprove {
		s.invalidateEntity(ctx, in.EntityType, in.EntityID)
	}
	return written, nil
}

// saveDraftTx 是 SaveDraft 与 SaveDrafts 共用的事务内写入体：事务由调用方开。
// 主语言原文永远取自 Provider，不采信调用方传入的源文本。
func (s *Service) saveDraftTx(ctx context.Context, tx *gorm.DB, in DraftInput) (l10n.Row, error) {
	slot, sourceText, err := s.resolveSlotTx(ctx, tx, in.ProjectID, in.EntityType, in.EntityID, in.SlotPath, in.Lang)
	if err != nil {
		return l10n.Row{}, mapWriteError(err)
	}
	engine := in.Engine
	if engine == "" {
		engine = l10n.EngineManual
	}
	text, nerr := s.normalizeSlotValue(ctx, in.ProjectID, in.EntityType, in.SlotPath, in.Lang, in.Text)
	if nerr != nil {
		return l10n.Row{}, nerr
	}
	if verr := l10n.ValidateValue(l10n.FieldSpec{Kind: slot.FieldKind}, text); verr != nil {
		if slot.FieldKind == l10n.KindSlug {
			return l10n.Row{}, l10nenums.Err(l10nenums.ErrBadSlug)
		}
		return l10n.Row{}, l10nenums.Err(l10nenums.ErrInvalidParam)
	}
	draft := l10n.Draft{Text: text, SourceText: sourceText, Engine: engine, JobID: in.JobID}
	existing, gerr := s.model.Store().GetTx(ctx, tx, in.ProjectID, slot)
	var row l10n.Row
	switch {
	case errors.Is(gerr, l10n.ErrNotFound):
		if in.ExpectedVersion != 0 {
			return l10n.Row{}, l10nenums.Err(l10nenums.ErrConflict)
		}
		row, err = s.model.Store().InsertDraftTx(ctx, tx, in.ProjectID, slot, draft)
	case gerr != nil:
		return l10n.Row{}, mapWriteError(gerr)
	default:
		if !in.AllowOverwrite && (in.ExpectedVersion == 0 || existing.Version != in.ExpectedVersion) {
			return l10n.Row{}, l10nenums.Err(l10nenums.ErrConflict)
		}
		if in.ExpectedSourceHash != "" && existing.DraftSourceHash != nil && *existing.DraftSourceHash != in.ExpectedSourceHash {
			return l10n.Row{}, l10nenums.Err(l10nenums.ErrConflict)
		}
		// 人工草稿不被 AI 覆盖。
		if engine == l10n.EngineAI && existing.DraftEngine != nil && *existing.DraftEngine != l10n.EngineAI {
			return l10n.Row{}, l10nenums.Err(l10nenums.ErrConflict)
		}
		row, err = s.model.Store().WriteDraftTx(ctx, tx, in.ProjectID, slot, l10n.Seq{
			RowToken: existing.RowToken, Version: existing.Version,
		}, draft)
	}
	if err != nil {
		return l10n.Row{}, mapWriteError(err)
	}
	// 提交后失效该槽位的读缓存：保存后立刻读必须看到库里的最新状态。
	s.invalidateSourceCacheAfterCommit(txCtxOf(tx, ctx), in.ProjectID, slot.Lang, in.SlotPath, sourceText)
	return row, nil
}

// ApproveDraft 把草稿提升为生效值；版本或源哈希不匹配即冲突（迟到回调被丢弃）。
func (s *Service) ApproveDraft(ctx context.Context, in ApproveInput) (l10n.Row, error) {
	row, err := s.approveDraft(ctx, in)
	if err != nil {
		return l10n.Row{}, mapWriteError(err)
	}
	s.invalidateEntity(ctx, in.EntityType, in.EntityID)
	return row, nil
}

func (s *Service) approveDraft(ctx context.Context, in ApproveInput) (l10n.Row, error) {
	return rls.InProjectScopeTx(ctx, s.db, in.ProjectID, func(tx *gorm.DB) (l10n.Row, error) {
		return s.approveDraftTx(ctx, tx, in)
	})
}

// approveDraftTx 是 approveDraft 与 SaveBatch 共用的事务内生效体：事务由调用方开。
func (s *Service) approveDraftTx(ctx context.Context, tx *gorm.DB, in ApproveInput) (l10n.Row, error) {
	{
		slot, sourceText, err := s.resolveSlotTx(ctx, tx, in.ProjectID, in.EntityType, in.EntityID, in.SlotPath, in.Lang)
		if err != nil {
			return l10n.Row{}, mapWriteError(err)
		}
		existing, gerr := s.model.Store().GetTx(ctx, tx, in.ProjectID, slot)
		if gerr != nil {
			return l10n.Row{}, mapWriteError(gerr)
		}
		if existing.DraftText == nil {
			return l10n.Row{}, l10nenums.Err(l10nenums.ErrConflict)
		}
		if in.ExpectedVersion != 0 && existing.Version != in.ExpectedVersion {
			return l10n.Row{}, l10nenums.Err(l10nenums.ErrConflict)
		}
		if in.ExpectedSourceHash != "" && existing.DraftSourceHash != nil && *existing.DraftSourceHash != in.ExpectedSourceHash {
			return l10n.Row{}, l10nenums.Err(l10nenums.ErrConflict)
		}
		sourceHash, herr := l10n.SourceHash(sourceText, slot.FieldKind)
		if herr != nil {
			return l10n.Row{}, mapWriteError(herr)
		}
		row, aerr := s.model.Store().ApproveDraftTx(ctx, tx, in.ProjectID, slot, l10n.Seq{
			RowToken: existing.RowToken, Version: existing.Version, SourceHash: sourceHash,
		}, sourceText, l10n.EngineManual, time.Now().UTC())
		if aerr != nil {
			return l10n.Row{}, mapWriteError(aerr)
		}
		// 生效值变了：提交后失效当前原文与旧已审原文对应的读缓存（读路径只看 approved 侧）。
		txCtx := txCtxOf(tx, ctx)
		s.invalidateSourceCacheAfterCommit(txCtx, in.ProjectID, slot.Lang, in.SlotPath, sourceText)
		if existing.ApprovedSourceText != nil && *existing.ApprovedSourceText != "" && *existing.ApprovedSourceText != sourceText {
			s.invalidateSourceCacheAfterCommit(txCtx, in.ProjectID, slot.Lang, in.SlotPath, *existing.ApprovedSourceText)
		}
		return row, nil
	}
}

// normalizeSlotValue 对 slug 槽位做归一化与保留前缀校验，其余槽位只去空白。
//
// 这里只做编辑态校验：不查 page_routes、不改任何线上路由，唯一性裁决
// 属于发布激活期的 page_routes(project_id, path)。
func (s *Service) normalizeSlotValue(ctx context.Context, projectID, entityType, slotPath, lang, value string) (string, error) {
	slugSlot, ok := s.registry.SlugSlotOf(entityType)
	if !ok || slugSlot != slotPath || s.slugPolicy == nil {
		return strings.TrimSpace(value), nil
	}
	policy, err := s.slugPolicy(ctx, projectID)
	if err != nil {
		return "", err
	}
	if def := strings.TrimSpace(policy.Rule.DefaultLang); def != "" && strings.EqualFold(def, strings.TrimSpace(lang)) {
		return "", l10nenums.Err(l10nenums.ErrSlugDefLang)
	}
	normalized, err := policy.Validate(value)
	if err != nil {
		return "", l10nenums.Err(l10nenums.ErrBadSlug)
	}
	return normalized, nil
}

// RestoreDefault 删除该槽位的译文，构建期回读主语言原文。
func (s *Service) RestoreDefault(ctx context.Context, projectID, entityType, entityID, slotPath, lang string) error {
	if err := s.restoreDefault(ctx, projectID, entityType, entityID, slotPath, lang); err != nil {
		return mapWriteError(err)
	}
	s.invalidateEntity(ctx, entityType, entityID)
	return nil
}

func (s *Service) restoreDefault(ctx context.Context, projectID, entityType, entityID, slotPath, lang string) error {
	return rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		slot, sourceText, err := s.resolveSlotTx(ctx, tx, projectID, entityType, entityID, slotPath, lang)
		if err != nil {
			return mapWriteError(err)
		}
		txCtx := txCtxOf(tx, ctx)
		existing, gerr := s.model.Store().GetTx(ctx, tx, projectID, slot)
		if errors.Is(gerr, l10n.ErrNotFound) {
			// 行已不在：顺手清掉可能残留的读缓存，代价是一次精确 Delete。
			s.invalidateSourceCacheAfterCommit(txCtx, projectID, slot.Lang, slotPath, sourceText)
			return nil
		}
		if gerr != nil {
			return mapWriteError(gerr)
		}
		if derr := s.model.Store().DeleteTx(ctx, tx, projectID, slot, l10n.Seq{
			RowToken: existing.RowToken, Version: existing.Version,
		}); derr != nil {
			return mapWriteError(derr)
		}
		// 恢复默认删掉了生效译文，构建期该回到主语言原文：提交后失效当前与旧已审原文的读缓存。
		s.invalidateSourceCacheAfterCommit(txCtx, projectID, slot.Lang, slotPath, sourceText)
		if existing.ApprovedSourceText != nil && *existing.ApprovedSourceText != "" && *existing.ApprovedSourceText != sourceText {
			s.invalidateSourceCacheAfterCommit(txCtx, projectID, slot.Lang, slotPath, *existing.ApprovedSourceText)
		}
		return nil
	})
}

// PurgeEntity 删除实体全部槽位行（实体删除/还原入口统一调用）。
func (s *Service) PurgeEntity(ctx context.Context, projectID, entityType, entityID string) (int64, error) {
	rows, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) ([]l10n.Row, error) {
		deleted, derr := s.model.PurgeEntityRowsTx(ctx, tx, projectID, entityType, entityID)
		if derr != nil {
			return nil, derr
		}
		txCtx := txCtxOf(tx, ctx)
		for _, r := range deleted {
			if r.ApprovedSourceText != nil && *r.ApprovedSourceText != "" {
				s.invalidateSourceCacheAfterCommit(txCtx, projectID, r.Lang, r.SlotPath, *r.ApprovedSourceText)
			}
		}
		return deleted, nil
	})
	if err != nil {
		return 0, err
	}
	if len(rows) > 0 {
		s.invalidateEntity(ctx, entityType, entityID)
	}
	return int64(len(rows)), nil
}

// PurgeSlotPrefix 删除某前缀下的槽位（Repeater 删项级联）。
func (s *Service) PurgeSlotPrefix(ctx context.Context, projectID, entityType, entityID, prefix string) (int64, error) {
	rows, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) ([]l10n.Row, error) {
		deleted, derr := s.model.PurgePrefixRowsTx(ctx, tx, projectID, entityType, entityID, prefix)
		if derr != nil {
			return nil, derr
		}
		txCtx := txCtxOf(tx, ctx)
		for _, r := range deleted {
			if r.ApprovedSourceText != nil && *r.ApprovedSourceText != "" {
				s.invalidateSourceCacheAfterCommit(txCtx, projectID, r.Lang, r.SlotPath, *r.ApprovedSourceText)
			}
		}
		return deleted, nil
	})
	if err != nil {
		return 0, err
	}
	if len(rows) > 0 {
		s.invalidateEntity(ctx, entityType, entityID)
	}
	return int64(len(rows)), nil
}

// resolveSlotTx 校验实体归属与槽位白名单，返回带真实主语言源文本的槽位。
func (s *Service) resolveSlotTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID, slotPath, lang string) (l10n.Slot, string, error) {
	slot, _, err := s.sourceSlotTx(ctx, tx, projectID, entityType, entityID, slotPath)
	if err != nil {
		return l10n.Slot{}, "", err
	}
	if strings.TrimSpace(lang) == "" {
		return l10n.Slot{}, "", l10nenums.BadRequest()
	}
	return l10n.Slot{
		EntityType: entityType, EntityID: entityID,
		SlotPath: slotPath, Lang: lang, FieldKind: slot.Kind,
	}, slot.Text, nil
}

// ownedSlots 在原文所属事务内核验实体。共享内容没有单一站点，保持工程范围。
func ownedSlots(ctx context.Context, tx *gorm.DB, provider l10n.Provider, projectID, entityID string) ([]l10n.SourceSlot, string, error) {
	if source, ok := provider.(l10n.SiteSlotProvider); ok {
		return source.OwnedSiteSlots(ctx, tx, projectID, entityID)
	}
	if err := provider.VerifyOwner(ctx, tx, projectID, entityID); err != nil {
		return nil, "", err
	}
	slots, err := provider.Slots(ctx, tx, projectID, entityID)
	return slots, "", err
}

// sourceSlotTx 同时供写入和预览使用，字段声明与原文都取自当前归属的实体。
func (s *Service) sourceSlotTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID, slotPath string) (l10n.SourceSlot, string, error) {
	provider, err := s.providerOf(entityType)
	if err != nil {
		return l10n.SourceSlot{}, "", err
	}
	slots, siteID, err := ownedSlots(ctx, tx, provider, projectID, entityID)
	if err != nil {
		return l10n.SourceSlot{}, "", facingL10nErr(err)
	}
	for _, slot := range slots {
		if slot.Path == slotPath {
			return slot, siteID, nil
		}
	}
	return l10n.SourceSlot{}, "", l10nenums.BadRequest()
}
