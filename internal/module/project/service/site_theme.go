package projectservice

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/designreset"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// InstallTheme 只创建新记录。站点外观、默认模板、发布记录均不变。
func (s *SiteService) InstallTheme(ctx context.Context, req *projectdto.SiteThemeInstallReq) (*projectdto.SiteThemeInstallResp, error) {
	if req == nil || req.Format != "go-wp-site-theme-v1" || len(req.Pages) == 0 || strings.TrimSpace(req.Name) == "" || uuid.Validate(req.ProjectID) != nil || uuid.Validate(req.SiteID) != nil {
		return nil, projectenums.Err(projectenums.ErrInvalidParam)
	}
	if s.themePages == nil || s.themeTemplates == nil {
		return nil, projectenums.Err(projectenums.ErrThemeInternal)
	}
	plan, err := prepareSiteTheme(req)
	if err != nil {
		return nil, err
	}
	return rls.InProjectScopeTx(ctx, s.db, req.ProjectID, func(tx *gorm.DB) (*projectdto.SiteThemeInstallResp, error) {
		txCtx := tx.Statement.Context
		if err := rls.LockProjectContentWrite(txCtx, tx, req.ProjectID); err != nil {
			return nil, err
		}
		site, err := s.sites.LockSiteTx(txCtx, tx, req.ProjectID, req.SiteID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, enums.Err(enums.ErrNotFound)
		}
		if err != nil {
			return nil, err
		}
		if err = s.themeTemplates.CreateThemeTemplatesTx(txCtx, tx, req.ProjectID, plan.templates); err != nil {
			return nil, err
		}
		_, err = createThemeTx(txCtx, tx, s.themes, s.templateCheck, plan.ids.ID, req.ProjectID, req.Name, plan.settings)
		if err != nil {
			return nil, err
		}
		if err = s.themePages.CreateThemePagesTx(txCtx, tx, req.ProjectID, site.ID, site.Appearance, plan.pages); err != nil {
			return nil, err
		}
		return &plan.ids, nil
	})
}

type siteThemePlan struct {
	ids       projectdto.SiteThemeInstallResp
	settings  json.RawMessage
	templates []projectdto.ThemeTemplateDraft
	pages     []projectdto.ThemePageDraft
}

// 先分配整包的新 ID，再解析引用。支持前向页面动作，不以旧站主键或路径查找其他工程的数据。
func prepareSiteTheme(req *projectdto.SiteThemeInstallReq) (*siteThemePlan, error) {
	design, err := importDesignOptions(req.DesignMode, req.DesignGroups)
	if err != nil {
		return nil, err
	}
	p := &siteThemePlan{ids: projectdto.SiteThemeInstallResp{ID: uuid.NewString(), Pages: map[string]string{}, Templates: map[string]string{}}}
	for _, t := range req.Templates {
		if strings.TrimSpace(t.Key) == "" || t.Key == "none" || p.ids.Templates[t.Key] != "" {
			return nil, ErrInvalidThemeSettings
		}
		p.ids.Templates[t.Key] = uuid.NewString()
	}
	for _, page := range req.Pages {
		if strings.TrimSpace(page.Key) == "" || p.ids.Pages[page.Key] != "" {
			return nil, ErrInvalidThemeSettings
		}
		p.ids.Pages[page.Key] = uuid.NewString()
	}
	settings, err := p.remap(req.Settings)
	if err != nil {
		return nil, err
	}
	p.settings, err = normalizeThemeSettings(settings)
	if err != nil {
		return nil, err
	}
	for _, t := range req.Templates {
		t.Key = p.ids.Templates[t.Key]
		t.DraftDocument, err = p.remap(t.DraftDocument)
		if err != nil {
			return nil, err
		}
		t.DraftDocument, err = importDesignDocument(t.DraftDocument, design)
		if err != nil {
			return nil, err
		}
		p.templates = append(p.templates, t)
	}
	templateIDs := make([]string, 0, len(p.templates))
	for _, draft := range p.templates {
		templateIDs = append(templateIDs, draft.Key)
	}
	for _, page := range req.Pages {
		page.Key = p.ids.Pages[page.Key]
		doc, err := p.remap(page.DraftDocument)
		if err != nil {
			return nil, err
		}
		page.DraftDocument, err = siteThemePage(doc, p.settings, p.ids.ID, templateIDs)
		if err != nil {
			return nil, err
		}
		page.DraftDocument, err = importDesignDocument(page.DraftDocument, design)
		if err != nil {
			return nil, err
		}
		p.pages = append(p.pages, page)
	}
	return p, nil
}

// 整站包只是内容。沿用来源设计时也记录导入属性，后续可由用户主动恢复继承。
// 页面和模板清洗后跟随目标站点，主题库仍保留来源设置，不写入目标站点的样式快照。
func importDesignOptions(mode string, groups []string) (designreset.Options, error) {
	opt := designreset.Options{Mode: "full"}
	if mode != "custom" && len(groups) != 0 {
		return opt, ErrInvalidThemeSettings
	}
	switch mode {
	case "", "source":
		opt.Mode = "fill"
	case "motion":
		opt.Groups = []string{"entrance", "interaction", "scroll"}
	case "theme":
		// 默认组覆盖视觉设计，保留构图、响应式尺寸和自定义样式。
	case "structure":
		opt.Groups = designreset.Groups()
	case "custom":
		opt.Mode, opt.Groups = mode, groups
	default:
		return opt, ErrInvalidThemeSettings
	}
	if err := designreset.Validate(opt); err != nil {
		return opt, ErrInvalidThemeSettings
	}
	return opt, nil
}

func importDesignDocument(doc json.RawMessage, opt designreset.Options) (json.RawMessage, error) {
	marked, err := designreset.Mark(doc, "import")
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	if opt.Mode == "fill" {
		return marked, nil
	}
	cleaned, _, err := designreset.Apply(marked, opt)
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	return cleaned, nil
}

func (p *siteThemePlan) remap(raw json.RawMessage) (json.RawMessage, error) {
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return nil, ErrInvalidThemeSettings
	}
	if err := p.rewrite(obj, ""); err != nil {
		return nil, err
	}
	return json.Marshal(obj)
}

func (p *siteThemePlan) rewrite(node any, field string) error {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			if err := p.rewrite(item, field); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, item := range v {
			id, ok := item.(string)
			if !ok {
				if err := p.rewrite(item, key); err != nil {
					return err
				}
				continue
			}
			if id == "" {
				continue
			}
			var next string
			switch {
			case key == "themeId" || key == "theme_id":
				delete(v, key)
				continue
			case nonPortableThemeField(key):
				return ErrInvalidThemeSettings
			case key == "pageId" || strings.HasSuffix(key, "PageId"):
				next = p.ids.Pages[id]
			case field == "slotTemplates" || key == "templateId" || strings.HasSuffix(key, "TemplateId"):
				if id == builder.StructureSlotHidden && field == "structureOverride" {
					continue
				}
				next = p.ids.Templates[id]
			default:
				continue
			}
			if next == "" {
				return ErrInvalidThemeSettings
			}
			v[key] = next
		}
	}
	return nil
}

// 这些值引用源工程私有数据或绑定内容，不允许原样写入另一工程。
func nonPortableThemeField(key string) bool {
	switch key {
	case "passwordHash", "password", "secret", "apiKey", "accessToken", "instanceId", "blockId", "panelBlockId", "contentTargetId", "entityId", "productId", "pickedIds", "categoryId",
		"filterCategoryId", "filterCategoryIds", "filterTagId", "filterTagIds", "filterBrandId", "filterBrandIds":
		return true
	}
	return false
}

// 固化原站外观与页面覆盖的合并结果。显式隐藏原站未使用的外壳，避免继承目标站的公告或弹窗。
func siteThemePage(doc, appearance json.RawMessage, themeID string, templateIDs []string) (json.RawMessage, error) {
	merged, err := pipeline.MergeAppearanceIntoDocument(doc, appearance)
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	var page map[string]json.RawMessage
	var settings map[string]json.RawMessage
	if json.Unmarshal(merged, &page) != nil || json.Unmarshal(page["settings"], &settings) != nil || settings == nil {
		return nil, ErrInvalidThemeSettings
	}
	var editor builder.EditorMetadata
	if raw := page["editor"]; len(raw) > 0 && json.Unmarshal(raw, &editor) != nil {
		return nil, ErrInvalidThemeSettings
	}
	editor.ThemeTemplateIDs, editor.SourceThemeID = templateIDs, themeID
	page["editor"], err = json.Marshal(editor)
	if err != nil {
		return nil, err
	}
	bindings, err := pipeline.ParseStructureBindings(merged)
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	override, err := pipeline.ParseStructureOverride(merged)
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	if override == nil {
		override = &builder.StructureOverride{}
	}
	ids := bindings.TemplateBindings()
	slot := func(key string) string {
		if ids[key] != "" {
			return ids[key]
		}
		return builder.StructureSlotHidden
	}
	override.HeaderTemplateID = slot("header")
	override.FooterTemplateID = slot("footer")
	override.AnnouncementTemplateID = slot("announcement")
	override.PopupTemplateID = slot("popup")
	settings["structureOverride"], err = json.Marshal(override)
	if err != nil {
		return nil, err
	}
	var design map[string]json.RawMessage
	if json.Unmarshal(settings["theme"], &design) != nil {
		return nil, ErrInvalidThemeSettings
	}
	for _, key := range []string{"headerTemplateId", "footerTemplateId", "slotTemplates", "announcementTemplateId", "popupTemplateId"} {
		delete(design, key)
	}
	settings["themeOverride"], err = json.Marshal(design)
	if err != nil {
		return nil, err
	}
	delete(settings, "theme")
	page["settings"], err = json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	return json.Marshal(page)
}
