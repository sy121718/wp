package projectservice

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
)

// UpdateScripts 是专用授权入口。锁内只变更脚本，不回写旧快照的站点名称或其他设置。
func (s *Service) UpdateScripts(ctx context.Context, form *projectdto.SiteScriptsForm) (bool, error) {
	if form == nil || strings.TrimSpace(form.ProjectID) == "" {
		return false, facing.WithStatus(ErrProjectRequired, http.StatusBadRequest)
	}
	head, ok := builder.NormalizeHeadScripts(strings.TrimSpace(form.HeadScripts))
	if !ok && strings.TrimSpace(form.HeadScripts) != "" {
		return false, facing.WithStatus(projectenums.Err(projectenums.SiteSettingsHeadScriptsInvalid), http.StatusBadRequest)
	}
	body, ok := builder.NormalizeBodyScripts(strings.TrimSpace(form.BodyScripts))
	if !ok && strings.TrimSpace(form.BodyScripts) != "" {
		return false, facing.WithStatus(projectenums.Err(projectenums.SiteSettingsBodyScriptsInvalid), http.StatusBadRequest)
	}
	id := strings.TrimSpace(form.ProjectID)
	changed := false
	err := s.model.Transaction(ctx, func(tx *gorm.DB) error {
		project, err := s.model.GetByIDForUpdateTx(ctx, tx, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return facing.WithStatus(ErrProjectNotFound, http.StatusNotFound)
		}
		if err != nil {
			return err
		}
		settings, err := mergeSiteScripts(project.Settings, head, body)
		if err != nil {
			return err
		}
		if settings == nil {
			return nil
		}
		changed = true
		return s.model.UpdateSettingsTx(ctx, tx, id, settings, time.Now().UTC())
	})
	if err != nil {
		return false, err
	}
	if changed {
		s.invalidateProjectCache(id)
	}
	return changed, nil
}

// mergeSiteScripts 只更新站点自定义脚本两个键，其他设置原样保留；
// 空值删除对应键（清空 = 停止注入）。
func mergeSiteScripts(raw json.RawMessage, headScripts, bodyScripts string) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
			return nil, ErrInvalidSettings
		}
	}
	changed := false
	setString := func(key, value string) error {
		raw, exists := obj[key]
		if !exists && value == "" {
			return nil
		}
		var old string
		if value != "" && exists && json.Unmarshal(raw, &old) == nil && old == value {
			return nil
		}
		changed = true
		if value == "" {
			delete(obj, key)
			return nil
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		obj[key] = encoded
		return nil
	}
	if err := setString("headScripts", headScripts); err != nil {
		return nil, err
	}
	if err := setString("bodyScripts", bodyScripts); err != nil {
		return nil, err
	}
	if !changed {
		return nil, nil
	}
	return json.Marshal(obj)
}
