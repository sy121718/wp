package projectservice

import (
	"context"
	"net/http"
	"sort"

	"gorm.io/gorm"

	"github.com/google/uuid"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// checkThemeRefsTx 主题和站点外观都把结构绑定放在顶层，不能按页面的 settings.structure 读取。
func checkThemeRefsTx(ctx context.Context, tx *gorm.DB, reader projectcontract.TemplateExistenceTxReader, projectID string, settings json.RawMessage) error {
	var bindings builder.StructureBindings
	if len(settings) > 0 && json.Unmarshal(settings, &bindings) != nil {
		return ErrInvalidThemeSettings
	}
	ids := make([]string, 0, len(bindings.SlotTemplates)+2)
	seen := map[string]bool{}
	for _, id := range bindings.TemplateBindings() {
		if uuid.Validate(id) != nil {
			return ErrInvalidThemeSettings
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	if err := rls.LockProjectContentWrite(ctx, tx, projectID); err != nil {
		return err
	}
	if reader == nil {
		return facing.WithStatus(facing.NewMessage("tplRefGone", ""), http.StatusConflict)
	}
	missing, err := reader.MissingTemplateIDsTx(ctx, tx, projectID, ids)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return facing.WithStatus(facing.NewMessage("tplRefGone", ""), http.StatusConflict)
	}
	return nil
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
