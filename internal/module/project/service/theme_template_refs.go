package projectservice

import (
	"context"
	"net/http"

	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// lockAndCheckThemeRefsTx 在主题写事务内先取工程内容写锁，再确认新引用的结构模板仍存在。
func (s *Service) lockAndCheckThemeRefsTx(ctx context.Context, tx *gorm.DB, projectID string, settings json.RawMessage) error {
	ids := templateIDsInThemeSettings(settings)
	if len(ids) == 0 {
		return nil
	}
	if err := rls.LockProjectContentWrite(ctx, tx, projectID); err != nil {
		return err
	}
	if s.templateCheck == nil {
		return facing.WithStatus(facing.NewMessage("tplRefGone", ""), http.StatusConflict)
	}
	missing, err := s.templateCheck.MissingTemplateIDsTx(ctx, tx, projectID, ids)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return facing.WithStatus(facing.NewMessage("tplRefGone", ""), http.StatusConflict)
	}
	return nil
}

// templateIDsInThemeSettings 返回主题设置里的结构模板绑定 id。
func templateIDsInThemeSettings(settings json.RawMessage) []string {
	if len(settings) == 0 {
		return nil
	}
	bindings, err := pipeline.ParseStructureBindings(settings)
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(bindings.SlotTemplates)+2)
	seen := map[string]bool{}
	for _, id := range bindings.TemplateBindings() {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

// ListThemeTemplateRefsTx 在调用方事务内反查工程主题 settings 引用的结构模板。
func (s *Service) ListThemeTemplateRefsTx(ctx context.Context, tx *gorm.DB, projectID string, templateIDs []string) ([]projectcontract.ThemeTemplateRef, error) {
	rows, err := s.model.ListThemeTemplateRefsTx(ctx, tx, projectID, templateIDs)
	if err != nil {
		return nil, err
	}
	out := make([]projectcontract.ThemeTemplateRef, 0, len(rows))
	for _, r := range rows {
		out = append(out, projectcontract.ThemeTemplateRef{
			ID:         r.ID,
			Name:       r.Name,
			Slot:       r.Slot,
			TemplateID: r.TemplateID,
		})
	}
	return out, nil
}

var _ projectcontract.ThemeTemplateRefTxReader = (*Service)(nil)
