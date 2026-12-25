package l10nservice

import (
	"context"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
)

// EditorSlots 把翻译中心的槽位事实投影成就地编辑需要的形状。
// 归属校验、白名单与批次读取全部复用 EntityDetailOf，不另写一套读逻辑。
func (s *Service) EditorSlots(ctx context.Context, projectID, entityType, entityID, lang string) ([]l10ncontract.EditorSlot, error) {
	detail, err := s.EntityDetailOf(ctx, projectID, entityType, entityID, lang)
	if err != nil {
		return nil, err
	}
	// 建议只为还没生效的槽位批量取回：已同步的槽位再套记忆没有意义。
	needMem := make([]SlotView, 0, len(detail.Slots))
	for _, slot := range detail.Slots {
		if slot.Missing || slot.Stale {
			needMem = append(needMem, slot)
		}
	}
	memByPath, _ := s.MemoryForSlots(ctx, projectID, lang, needMem, 1)
	out := make([]l10ncontract.EditorSlot, 0, len(detail.Slots))
	for _, slot := range detail.Slots {
		var suggestions []l10ncontract.MemorySuggestion
		if (slot.Missing || slot.Stale) && len(memByPath[slot.Path]) > 0 {
			hit := memByPath[slot.Path][0]
			suggestions = append(suggestions, l10ncontract.MemorySuggestion{SourceText: hit.SourceText, Text: hit.Text})
		}
		out = append(out, l10ncontract.EditorSlot{
			Path:           slot.Path,
			Kind:           string(slot.Kind),
			Source:         slot.Source,
			Approved:       slot.Approved,
			ApprovedSource: slot.ApprovedSource,
			Draft:          slot.Draft,
			DraftEngine:    slot.DraftEngine,
			Version:        slot.Version,
			Missing:        slot.Missing,
			Stale:          slot.Stale,
			Synced:         slot.Synced,
			DraftStale:     slot.DraftStale,
			Suggestions:    suggestions,
		})
	}
	return out, nil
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
	facts.Rows = slots
	return facts, nil
}

// providerOfErr 只做存在性判断，避免为未注册实体类型取归属而报错。
func (s *Service) providerOfErr(entityType string) error {
	_, err := s.providerOf(entityType)
	return err
}
