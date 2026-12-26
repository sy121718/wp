package service

import (
	"context"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
)

// ProjectLangs 返回工程启用语种与主语言：顶栏切换器与「是否主语言」判定共用。
func (s *Service) ProjectLangs(ctx context.Context, projectID string) (langs []string, defaultLang string, err error) {
	if s == nil || s.projects == nil || strings.TrimSpace(projectID) == "" {
		return nil, "", nil
	}
	defaultLang, err = s.projects.DefaultLocale(ctx, projectID)
	if err != nil {
		return nil, "", err
	}
	langs, err = s.projects.EnabledLangs(ctx, projectID)
	if err != nil {
		return nil, "", err
	}
	if len(langs) == 0 && defaultLang != "" {
		langs = []string{defaultLang}
	}
	return langs, defaultLang, nil
}

// NormalizeLang 把请求语种规整到工程启用集合：空值或未知语言回退主语言。
func (s *Service) NormalizeLang(ctx context.Context, projectID, lang string) (string, string, error) {
	langs, defaultLang, err := s.ProjectLangs(ctx, projectID)
	if err != nil {
		return "", "", err
	}
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return defaultLang, defaultLang, nil
	}
	for _, item := range langs {
		if item == lang {
			return lang, defaultLang, nil
		}
	}
	return defaultLang, defaultLang, nil
}

// L10nSlots 读取某实体在当前编辑语种下的槽位事实（含归属校验与白名单）。
func (s *Service) L10nSlots(ctx context.Context, projectID, entityType, entityID, lang string) (l10ncontract.EditorSlots, error) {
	if s == nil || s.slots == nil {
		return l10ncontract.EditorSlots{}, nil
	}
	return s.slots.EditorSlots(ctx, projectID, entityType, entityID, lang)
}
