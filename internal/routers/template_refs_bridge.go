package routers

import (
	"context"
	"strings"

	"gorm.io/gorm"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/rls"
)

// compositeTemplateRefReader 在组合根汇总外部模块引用 content_templates / content_template_versions
// 的事务内契约读口（页面草稿/历史/依赖、展示实例、文档快照、工程主题），供模板删除保护使用。
// site_template_bindings 属 contenttemplate 自表，已下沉至其 delete 事务内直接校验。
type compositeTemplateRefReader struct {
	pages         pagecontract.TemplateRefTxReader
	presentations presentationcontract.TemplateRefTxReader
	projects      projectcontract.ThemeTemplateRefTxReader
}

func NewCompositeTemplateRefReader(
	pages pagecontract.TemplateRefTxReader,
	presentations presentationcontract.TemplateRefTxReader,
	projects projectcontract.ThemeTemplateRefTxReader,
) contenttemplatecontract.TemplateReferenceTxReader {
	return &compositeTemplateRefReader{
		pages:         pages,
		presentations: presentations,
		projects:      projects,
	}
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

	if r.presentations != nil && (len(query.TemplateIDs) > 0 || len(query.VersionIDs) > 0) {
		presRefs, err := r.presentations.ListTemplateRefsTx(ctx, tx, projectID, query.TemplateIDs, query.VersionIDs)
		if err != nil {
			return nil, err
		}
		for _, ref := range presRefs {
			out = append(out, contenttemplatecontract.TemplateReferenceRow{
				TemplateID: ref.TemplateID,
				Kind:       contenttemplatecontract.TemplateReferenceKindInstance,
				EntityID:   ref.EntityID,
				Label:      ref.Label,
				Detail:     ref.Detail,
			})
		}
	}

	if r.projects != nil && len(query.TemplateIDs) > 0 {
		themeRefs, err := r.projects.ListThemeTemplateRefsTx(ctx, tx, projectID, query.TemplateIDs)
		if err != nil {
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
	}

	return out, nil
}
