package projectservice

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

// ThemeManagement 列表与发布共用默认颜色，按实际生效的槽位统计绑定。
func ThemeManagement(ctx context.Context, projects ThemeCatalog, requested string, sites *SiteService) (*projectdto.ThemeManagePageResp, error) {
	scope, err := siteProject(ctx, projects, requested)
	if err != nil {
		return nil, err
	}
	page := &projectdto.ThemeManagePageResp{Projects: scope.Projects, SelectedProjectID: scope.SelectedProjectID}
	if page.SelectedProjectID == "" {
		return page, nil
	}
	if sites != nil {
		page.Sites, err = sites.ListSites(ctx, page.SelectedProjectID)
		if err != nil {
			return nil, err
		}
	}
	themes, err := projects.ListThemes(ctx, page.SelectedProjectID)
	if err != nil {
		return nil, err
	}
	defaults := builder.DefaultThemeSettings()
	for _, theme := range themes {
		settings, err := ParseThemeSettings(theme.Settings)
		if err != nil {
			return nil, err
		}
		var bindings builder.StructureBindings
		if len(theme.Settings) > 0 && json.Unmarshal(theme.Settings, &bindings) != nil {
			return nil, ErrInvalidThemeSettings
		}
		colors := builder.MergeThemeSettings(defaults, settings).Colors
		page.Themes = append(page.Themes, projectdto.ThemeRowResp{
			ID: theme.ID, ProjectID: theme.ProjectID, Name: theme.Name,
			CreatedAt: theme.CreatedAt, UpdatedAt: theme.UpdatedAt,
			Palette:      []string{colors.Primary, colors.Secondary, colors.Accent, colors.Text, colors.Background},
			BindingCount: len(bindings.TemplateBindings()),
		})
	}
	return page, nil
}

type structureGroup struct {
	matched bool
	name    string
	options []projectdto.StructureTemplateOptionResp
}

// 同一候选列表按槽位分组。默认模板与当前主题绑定是两件事。
func structureChoices(opts []projectcontract.StructureTemplateOption, bindings builder.StructureBindings) map[string]structureGroup {
	ids := bindings.TemplateBindings()
	groups := make(map[string]structureGroup, 4)
	for _, o := range opts {
		group := groups[o.EntityType]
		if o.ID != "" && o.ID == ids[o.EntityType] {
			group.matched = true
			group.name = o.Name
		}
		group.options = append(group.options, projectdto.StructureTemplateOptionResp{ID: o.ID, Name: o.Name, IsDefault: o.IsDefault})
		groups[o.EntityType] = group
	}
	return groups
}

type themeReader interface {
	workbenchSettingsReader
	ListThemeCopySources(context.Context, string) ([]projectdto.ThemeCopySourceResp, error)
}

// ThemeSettings 必须在所有结构候选读取成功后才能交付可写表单。
func ThemeSettings(ctx context.Context, projects themeReader, themeID string, preview projectcontract.ThemePreviewer) (*projectdto.ThemeSettingsPageResp, error) {
	theme, err := projects.GetTheme(ctx, themeID)
	if err != nil {
		return nil, err
	}
	if theme == nil {
		return nil, ErrThemeNotFound
	}
	ts, raw, err := themeFacts(theme.Settings)
	if err != nil {
		return nil, err
	}
	var b builder.StructureBindings
	if len(theme.Settings) > 0 && json.Unmarshal(theme.Settings, &b) != nil {
		return nil, ErrInvalidThemeSettings
	}
	opts, err := projects.StructureTemplateOptions(ctx, theme.ProjectID)
	if err != nil {
		return nil, err
	}
	groups := structureChoices(opts, b)
	sources, err := projects.ListThemeCopySources(ctx, theme.ProjectID)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(ts)
	if err != nil {
		return nil, err
	}
	var pages []projectdto.ThemePreviewPage
	if preview != nil {
		pages, err = preview.ThemePreviewPages(ctx, theme.ProjectID)
		if err != nil {
			return nil, err
		}
	}
	return &projectdto.ThemeSettingsPageResp{
		PreviewPages: pages, CanPreviewPages: preview != nil,
		ThemeID: theme.ID, ThemeName: theme.Name, ProjectID: theme.ProjectID, CopySources: sources,
		Presets: themePresetKeys(), PresetsJSON: ThemePresetsJSON(),
		PColor: ts.Colors.Primary, TColor: ts.Colors.Text, BgColor: ts.Colors.Background, SColor: ts.Colors.Surface, BdColor: ts.Colors.Border, FontFamily: ts.Typography.Body.FontFamily,
		ContrastWarnings: themeContrastWarnings(ts), ThemeSettingsJSON: string(encoded), Values: raw,
		TemplateMatched:  map[string]bool{"header": groups["header"].matched, "footer": groups["footer"].matched, "announcement": groups["announcement"].matched, "popup": groups["popup"].matched},
		HeaderTemplateID: b.HeaderTemplateID, FooterTemplateID: b.FooterTemplateID,
		AnnouncementTemplateID: b.SlotTemplates["announcement"], PopupTemplateID: b.SlotTemplates["popup"],
		HeaderTemplateOptions: groups["header"].options, FooterTemplateOptions: groups["footer"].options,
		AnnouncementTemplateOptions: groups["announcement"].options, PopupTemplateOptions: groups["popup"].options,
		MobileToolbarBuiltins:    mobileToolbarBuiltins(ts.MobileToolbar.Items),
		MobileToolbarCustom:      buildMobileToolbarCustom(ts.MobileToolbar.Custom),
		MobileToolbarIconOptions: builder.MobileToolbarCustomIcons(), CustomFonts: buildThemeCustomFonts(ts.Typography.CustomFonts),
	}, nil
}

func themeFacts(raw json.RawMessage) (*builder.ThemeSettings, map[string]string, error) {
	ts, err := ParseThemeSettings(raw)
	if err != nil {
		return nil, nil, err
	}
	var values map[string]any
	if len(raw) > 0 && json.Unmarshal(raw, &values) != nil {
		return nil, nil, ErrInvalidThemeSettings
	}
	return ts, flattenThemeValues(values), nil
}

func WorkbenchGlobal(req projectdto.GlobalPanelReq) (*projectdto.GlobalPanelView, error) {
	v := &projectdto.GlobalPanelView{ThemeID: strings.TrimSpace(req.ThemeID), ProjectID: strings.TrimSpace(req.ProjectID), Workbench: true}
	if sid := strings.TrimSpace(req.SiteID); sid != "" {
		// 此分支只预览画布传来的配色，不授权读写站点或主题库。
		ts, err := ParseThemeSettings(req.Settings)
		if err != nil {
			return nil, err
		}
		effective := builder.MergeThemeSettings(builder.DefaultThemeSettings(), ts)
		raw, err := json.Marshal(effective)
		if err != nil {
			return nil, err
		}
		var values map[string]any
		if err = json.Unmarshal(raw, &values); err != nil {
			return nil, err
		}
		v.SiteID = sid
		v.ThemeID = ""
		v.Values = flattenThemeValues(values)
		v.Presets = themePresetKeys()
		v.PresetsJSON = ThemePresetsJSON()
		return v, nil
	}
	if v.ThemeID == "" {
		return v, nil
	}
	ts, values, err := themeFacts(req.Settings)
	if err != nil {
		return nil, err
	}
	v.Values = values
	v.ContrastWarnings = themeContrastWarnings(ts)
	v.CustomFonts = buildThemeCustomFonts(ts.Typography.CustomFonts)
	v.Presets = themePresetKeys()
	v.PresetsJSON = ThemePresetsJSON()
	return v, nil
}

func mobileToolbarBuiltins(itemsRaw string) []projectdto.MobileToolbarBuiltinOptionResp {
	checkedSet := make(map[string]bool)
	for _, k := range builder.MobileToolbarItemKeys(itemsRaw) {
		checkedSet[k] = true
	}
	defs := builder.MobileToolbarBuiltins()
	out := make([]projectdto.MobileToolbarBuiltinOptionResp, 0, len(defs))
	for _, d := range defs {
		out = append(out, projectdto.MobileToolbarBuiltinOptionResp{
			Key:       d.Key,
			Path:      d.Path,
			DefaultOn: d.DefaultOn,
			Checked:   checkedSet[d.Key],
		})
	}
	return out
}

func buildMobileToolbarCustom(custom []builder.ThemeMobileToolbarItem) []projectdto.MobileToolbarCustomItemResp {
	if len(custom) == 0 {
		return nil
	}
	out := make([]projectdto.MobileToolbarCustomItemResp, 0, len(custom))
	for _, it := range custom {
		out = append(out, projectdto.MobileToolbarCustomItemResp{
			Label: it.Label,
			URL:   it.URL,
			Icon:  it.Icon,
		})
	}
	return out
}

func buildThemeCustomFonts(fonts []builder.ThemeCustomFont) []projectdto.ThemeCustomFontResp {
	out := make([]projectdto.ThemeCustomFontResp, 0, len(fonts))
	for _, f := range fonts {
		out = append(out, projectdto.ThemeCustomFontResp{Family: f.Family, URL: f.URL, Weight: f.Weight, Style: f.Style})
	}
	return out
}

func flattenThemeValues(obj map[string]any) map[string]string {
	out := map[string]string{}
	var walk func(prefix string, cur any)
	walk = func(prefix string, cur any) {
		switch v := cur.(type) {
		case map[string]any:
			for k, child := range v {
				key := k
				if prefix != "" {
					key = prefix + "." + k
				}
				walk(key, child)
			}
		case string:
			if prefix != "" {
				out[prefix] = v
			}
		case bool:
			if prefix != "" {
				if v {
					out[prefix] = "true"
				} else {
					out[prefix] = "false"
				}
			}
		case float64:
			if prefix != "" {
				out[prefix] = strconv.FormatFloat(v, 'f', -1, 64)
			}
		}
	}
	walk("", obj)
	return out
}

func themeContrastWarnings(ts *builder.ThemeSettings) []projectdto.ThemeContrastWarningResp {
	warnings := builder.ThemeContrastWarnings(ts)
	if len(warnings) == 0 {
		return nil
	}
	out := make([]projectdto.ThemeContrastWarningResp, 0, len(warnings))
	for _, w := range warnings {
		out = append(out, projectdto.ThemeContrastWarningResp{Pair: w.Pair, Ratio: w.Ratio, Target: w.Target})
	}
	return out
}

// PreviewThemePage 与应用主题使用相同的外观字段。禁止客户端指定工程、站点、文档或发布路径。
func PreviewThemePage(ctx context.Context, themes workbenchSettingsReader, pages projectcontract.ThemePreviewer, req *projectdto.ThemePreviewFormReq) ([]byte, error) {
	if pages == nil || req == nil || uuid.Validate(req.ID) != nil {
		return nil, ErrThemeNotFound
	}
	theme, err := themes.GetTheme(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	settings, err := themeFormSettings(theme, &req.ThemeSettingsFormReq)
	if err != nil {
		return nil, err
	}
	appearance, err := stripThemeSourceIDs(settings)
	if err != nil {
		return nil, err
	}
	// 预览编译器对丢失的模板允许占位，新的错误绑定应在这里先拒绝。
	var bindings builder.StructureBindings
	if err := json.Unmarshal(appearance, &bindings); err != nil {
		return nil, ErrInvalidThemeSettings
	}
	if ids := bindings.TemplateBindings(); len(ids) != 0 {
		opts, err := themes.StructureTemplateOptions(ctx, theme.ProjectID)
		if err != nil {
			return nil, err
		}
		matches := structureChoices(opts, bindings)
		for _, slot := range []string{"header", "footer", "announcement", "popup"} {
			if ids[slot] != "" && !matches[slot].matched {
				return nil, ErrInvalidThemeSettings
			}
		}
	}
	return pages.CompileThemePreview(ctx, theme.ProjectID, req.PreviewPageID, appearance)
}
