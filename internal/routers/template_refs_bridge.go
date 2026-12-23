package routers

import (
	"context"
	"strings"

	"gorm.io/gorm"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	"go_wp/pkg/rls"
)

// compositeTemplateRefReader 在组合根汇总所有引用 content_templates / content_template_versions
// 的事务内读口（页面草稿/历史/依赖、展示实例、站点默认绑定、文档快照），供模板删除保护使用。
type compositeTemplateRefReader struct {
	pages pagecontract.TemplateRefTxReader
}

func NewCompositeTemplateRefReader(pages pagecontract.TemplateRefTxReader) contenttemplatecontract.TemplateReferenceTxReader {
	return &compositeTemplateRefReader{pages: pages}
}

func (r *compositeTemplateRefReader) ListTemplateReferencesTx(ctx context.Context, tx *gorm.DB, projectID string,
	query *contenttemplatecontract.TemplateRefQuery) ([]contenttemplatecontract.TemplateReferenceRow, error) {
	if query == nil || (len(query.TemplateIDs) == 0 && len(query.VersionIDs) == 0) {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var out []contenttemplatecontract.TemplateReferenceRow

	if r.pages != nil && len(query.TemplateIDs) > 0 {
		pageRefs, err := r.pages.ListPageTemplateRefsTx(ctx, tx, projectID, query.TemplateIDs)
		if err != nil {
			return nil, err
		}
		for _, ref := range pageRefs {
			label := strings.TrimSpace(ref.Title)
			if label == "" {
				label = ref.Path
			}
			out = append(out, contenttemplatecontract.TemplateReferenceRow{
				TemplateID: ref.TemplateID,
				Kind:       contenttemplatecontract.TemplateReferenceKindPage,
				EntityID:   ref.PageID,
				Label:      label,
				Detail:     strings.Join(ref.Slots, ","),
			})
		}
	}

	if len(query.TemplateIDs) > 0 {
		// 硬外键未设 ON DELETE，即使展示实例已软删仍会阻塞模板删除，因此不按 deleted_at 过滤（BUG-063）。
		var instances []struct {
			ID         string
			TemplateID string
			URLPath    string
			EntityType string
		}
		if err := tx.WithContext(ctx).Table("presentation_instances").
			Select("id, template_id, url_path, entity_type").
			Where("project_id = ? AND template_id IN ?", projectID, query.TemplateIDs).
			Order("id ASC").Scan(&instances).Error; err != nil {
			return nil, err
		}
		for _, inst := range instances {
			out = append(out, contenttemplatecontract.TemplateReferenceRow{
				TemplateID: inst.TemplateID,
				Kind:       contenttemplatecontract.TemplateReferenceKindInstance,
				EntityID:   inst.ID,
				Label:      inst.URLPath,
				Detail:     inst.EntityType,
			})
		}

		// 检查工程主题 settings 中绑定的结构模板（headerTemplateId / footerTemplateId / slotTemplates.*）（BUG-062）。
		var themeRefs []struct {
			ID         string
			Name       string
			Slot       string
			TemplateID string
		}
		if err := tx.WithContext(ctx).Raw(`
			SELECT t.id, t.name, ref.slot, ref.template_id
			FROM public.themes t
			CROSS JOIN LATERAL (
				SELECT 'headerTemplateId' AS slot, t.settings->>'headerTemplateId' AS template_id
				UNION ALL
				SELECT 'footerTemplateId' AS slot, t.settings->>'footerTemplateId' AS template_id
				UNION ALL
				SELECT kv.key AS slot, kv.value AS template_id
				FROM jsonb_each_text(
					CASE WHEN jsonb_typeof(t.settings->'slotTemplates') = 'object'
						THEN t.settings->'slotTemplates' ELSE '{}'::jsonb END
				) AS kv(key, value)
			) AS ref
			WHERE t.project_id = ?
			  AND ref.template_id IS NOT NULL
			  AND ref.template_id <> ''
			  AND ref.template_id IN ?
			ORDER BY t.id ASC, ref.slot ASC
		`, projectID, query.TemplateIDs).Scan(&themeRefs).Error; err != nil {
			return nil, err
		}
		for _, tr := range themeRefs {
			out = append(out, contenttemplatecontract.TemplateReferenceRow{
				TemplateID: tr.TemplateID,
				Kind:       contenttemplatecontract.TemplateReferenceKindTheme,
				EntityID:   tr.ID,
				Label:      tr.Name,
				Detail:     tr.Slot,
			})
		}

		var bindings []struct {
			SiteID       string
			TemplateID   string
			EntityType   string
			TemplateRole string
		}
		if err := tx.WithContext(ctx).Table("site_template_bindings").
			Select("site_id, template_id, entity_type, template_role").
			Where("project_id = ? AND template_id IN ?", projectID, query.TemplateIDs).
			Order("site_id ASC, entity_type ASC, template_role ASC").Scan(&bindings).Error; err != nil {
			return nil, err
		}
		for _, b := range bindings {
			out = append(out, contenttemplatecontract.TemplateReferenceRow{
				TemplateID: b.TemplateID,
				Kind:       contenttemplatecontract.TemplateReferenceKindTheme,
				EntityID:   b.SiteID,
				Label:      b.EntityType + "/" + b.TemplateRole,
				Detail:     "site_template_bindings",
			})
		}
	}

	if len(query.VersionIDs) > 0 {
		var snaps []struct {
			ID                     string
			PresentationInstanceID string
			TemplateID             string
		}
		if err := tx.WithContext(ctx).Table("document_snapshots AS s").
			Select("s.id, s.presentation_instance_id, v.template_id").
			Joins("JOIN content_template_versions AS v ON v.id = s.source_template_version_id").
			Where("s.source_template_version_id IN ?", query.VersionIDs).
			Where("EXISTS (SELECT 1 FROM presentation_instances AS p WHERE p.id = s.presentation_instance_id AND p.project_id = ?)", projectID).
			Order("s.id ASC").Scan(&snaps).Error; err != nil {
			return nil, err
		}
		for _, s := range snaps {
			out = append(out, contenttemplatecontract.TemplateReferenceRow{
				TemplateID: s.TemplateID,
				Kind:       contenttemplatecontract.TemplateReferenceKindInstance,
				EntityID:   s.PresentationInstanceID,
				Label:      "document_snapshot",
				Detail:     s.ID,
			})
		}
	}

	return out, nil
}
