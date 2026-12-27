package l10nservice

import (
	"context"
	"slices"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10ndto "go_wp/internal/module/l10n/dto"
	"go_wp/pkg/logger"
)

// EditorSlots 把翻译中心的槽位事实投影成就地编辑需要的形状。
// 归属校验、白名单与批次读取全部复用 EntityDetailOf，不另写一套读逻辑。
func (s *Service) EditorSlots(ctx context.Context, projectID, entityType, entityID, lang string) (l10ncontract.EditorSlots, error) {
	detail, err := s.EntityDetailOf(ctx, projectID, entityType, entityID, lang)
	if err != nil {
		return l10ncontract.EditorSlots{}, err
	}
	// 建议只为还没生效的槽位批量取回：已同步的槽位再套记忆没有意义。
	needMem := make([]SlotView, 0, len(detail.Slots))
	for _, slot := range detail.Slots {
		if slot.Missing || slot.Stale {
			needMem = append(needMem, slot)
		}
	}
	memByPath := s.editorSuggestions(ctx, projectID, lang, needMem, 1)
	return editorSlots(detail.Slots, memByPath), nil
}

// Editor 为翻译中心和保存后的局部刷新返回同一组事实。
func (s *Service) Editor(ctx context.Context, req l10ndto.ListReq, defaultLang string, langs []string, mayAI bool) (l10ndto.EditorFacts, error) {
	out := editorLanguages(defaultLang, langs, req.Lang)
	out.ProjectID, out.EntityType = req.ProjectID, req.EntityType
	if req.EntityType == "" {
		return out, nil
	}
	if mayAI {
		targets, err := s.translationLangs(ctx, req.ProjectID)
		if err != nil {
			return out, err
		}
		out.AITargetLangs = targets
		out.AILangEnabled = slices.Contains(targets, out.Lang)
	}
	detail, err := s.entityDetail(ctx, req.ProjectID, req.EntityType, req.EntityID, out.Lang, &out)
	if err != nil {
		return out, err
	}
	out.EntityID, out.EntityKind, out.Lang = detail.EntityID, detail.EntityKind, detail.Lang
	out.Title, out.Path = detail.Title, detail.Path
	if strings.TrimSpace(out.Title) == "" {
		out.Title = detail.EntityID
	}
	memByPath := s.editorSuggestions(ctx, req.ProjectID, out.Lang, detail.Slots, 5)
	out.Slots = editorSlots(detail.Slots, memByPath)
	// 角色选择是可选增强。局部刷新时，读取失败不应将已经完成的人工保存误报为失败。
	if s.experts != nil && len(out.AIRoleFields) > 0 {
		options, err := s.experts.TranslationExperts(ctx, req.ProjectID, detail.siteID, out.Lang)
		if err != nil {
			logger.Scene("l10n").With("project_id", req.ProjectID).With("err", err).Warn("读取个人市场角色失败")
		} else {
			out.AIExperts = options
		}
	}
	return out, nil
}

// 翻译记忆仅提供建议。查询失败时仍保留已读取的译文和版本，避免误报已提交的保存失败。
func (s *Service) editorSuggestions(ctx context.Context, projectID, lang string, slots []SlotView, limit int) map[string][]l10ndto.Suggestion {
	suggestions, err := s.MemoryForSlots(ctx, projectID, lang, slots, limit)
	if err != nil {
		logger.Scene("l10n").With("project_id", projectID).With("err", err).Warn("读取翻译记忆建议失败")
		return nil
	}
	return suggestions
}

func editorLanguages(defaultLang string, langs []string, lang string) l10ndto.EditorFacts {
	if defaultLang == "" && len(langs) > 0 {
		defaultLang = langs[0]
	}
	out := l10ndto.EditorFacts{DefaultLang: defaultLang, Lang: lang}
	for _, l := range langs {
		if l != defaultLang {
			out.TargetLangs = append(out.TargetLangs, l)
		}
	}
	if lang == "" {
		out.Lang = defaultLang
		if len(out.TargetLangs) > 0 {
			out.Lang = out.TargetLangs[0]
		}
	}
	return out
}

func editorSlots(slots []SlotView, memByPath map[string][]l10ndto.Suggestion) l10ndto.EditorSlots {
	out := l10ndto.EditorSlots{Rows: make([]l10ndto.EditorRow, 0, len(slots))}
	for _, slot := range slots {
		if slot.Synced {
			out.Synced++
		} else {
			out.Todo++
		}
		out.Rows = append(out.Rows, l10ndto.EditorRow{
			Path: slot.Path, Kind: string(slot.Kind), Source: slot.Source,
			Approved: slot.Approved, ApprovedSource: slot.ApprovedSource, Draft: slot.Draft, DraftEngine: slot.DraftEngine, Version: slot.Version,
			Missing: slot.Missing, Stale: slot.Stale, Synced: slot.Synced, DraftStale: slot.DraftStale, Suggestions: memByPath[slot.Path],
		})
	}
	return out
}

// EditFacts 给出编辑页所需的语种清单与当前语种槽位。
// 未启用多语种、或语种就是主语言时 Localized=false，编辑页保持原样。
func (s *Service) EditFacts(ctx context.Context, projectID, entityType, entityID, lang string) (l10ncontract.EditFacts, error) {
	facts := l10ncontract.EditFacts{ProjectID: projectID, EntityType: entityType, EntityID: entityID}
	langs, defLang, err := s.LocalesOf(ctx, projectID)
	if err != nil {
		return facts, err
	}
	facts.Langs, facts.DefaultLang = langs, defLang
	lang = strings.TrimSpace(lang)
	if lang == "" {
		lang = facts.DefaultLang
	}
	facts.Lang = lang
	if lang == "" || lang == facts.DefaultLang {
		return facts, nil
	}
	facts.Localized = true
	if strings.TrimSpace(entityID) == "" || s.providerOfErr(entityType) != nil {
		return facts, nil
	}
	slots, err := s.EditorSlots(ctx, projectID, entityType, entityID, lang)
	if err != nil {
		return facts, err
	}
	facts.Slots = slots
	return facts, nil
}

// providerOfErr 只做存在性判断，避免为未注册实体类型取归属而报错。
func (s *Service) providerOfErr(entityType string) error {
	_, err := s.providerOf(entityType)
	return err
}
