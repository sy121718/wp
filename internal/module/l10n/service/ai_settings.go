package l10nservice

import (
	"context"
	"errors"

	"gorm.io/gorm"

	l10nenums "go_wp/internal/module/l10n/enums"
	l10nmodel "go_wp/internal/module/l10n/model"
	"go_wp/pkg/rls"
)

// SettingsInput 是工程级 AI 预译设置的一次保存。
type SettingsInput struct {
	ProjectID       string
	AutoTranslate   bool
	ProviderKey     string
	Model           string
	MaxConcurrency  int
	BatchLimit      int
	UpdateBy        int64
	ExpectedVersion int64
}

// Settings 读工程设置（无行返回默认值）。
func (s *Service) Settings(ctx context.Context, projectID string) (l10nmodel.Setting, error) {
	return s.settings.Get(ctx, projectID)
}

// SaveSettings 保存工程设置；版本不匹配返回 l10nConflict（409）。
func (s *Service) SaveSettings(ctx context.Context, in SettingsInput) (l10nmodel.Setting, error) {
	setting := l10nmodel.Setting{
		ProjectID: in.ProjectID, AutoTranslate: in.AutoTranslate,
		ProviderKey: trimSetting(in.ProviderKey), Model: trimSetting(in.Model),
		MaxConcurrency: in.MaxConcurrency, BatchLimit: in.BatchLimit,
		UpdateBy: in.UpdateBy, Version: in.ExpectedVersion,
	}
	if setting.MaxConcurrency < 1 || setting.MaxConcurrency > 8 {
		setting.MaxConcurrency = 2
	}
	if setting.BatchLimit < 1 || setting.BatchLimit > 100 {
		setting.BatchLimit = 20
	}
	if setting.AutoTranslate && s.translator == nil {
		return setting, l10nenums.Err(l10nenums.ErrNoAI)
	}
	err := rls.InProjectScope(ctx, s.db, in.ProjectID, func(tx *gorm.DB) error {
		return s.settings.SaveTx(ctx, tx, setting)
	})
	if err != nil {
		if errors.Is(err, l10nmodel.ErrSettingConflict) {
			return setting, l10nenums.Err(l10nenums.ErrSetConflict)
		}
		return setting, err
	}
	setting.Version = in.ExpectedVersion + 1
	return setting, nil
}

func trimSetting(v string) string {
	out := make([]rune, 0, len(v))
	for _, r := range v {
		if r == ' ' || r == 9 || r == 10 || r == 13 {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}
