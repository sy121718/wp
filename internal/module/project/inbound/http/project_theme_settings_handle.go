package projecthttp

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func propString(obj map[string]any, path string) string {
	var cur any = obj
	for _, seg := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = m[seg]
		if !ok {
			return ""
		}
	}
	s, _ := cur.(string)
	return s
}

// ThemeSettingsPageTemplate 是主题设置页的模板。
const ThemeSettingsPageTemplate = "admin/project/theme_settings"

const themeSettingsSavedTextFallback = "主题设置已保存，该主题下页面已标记待重建 —— 重新构建后新样式才会出现在访问面。"

type themeSettingsJSON struct {
	builder.ThemeSettings

	HeaderTemplateID string            `json:"headerTemplateId,omitempty"`
	FooterTemplateID string            `json:"footerTemplateId,omitempty"`
	SlotTemplates    map[string]string `json:"slotTemplates,omitempty"`
}

func (h *themeAdminHandle) ThemeSettings(c *web.Ctx) {
	query, err := binding.ParseQuery[projectdto.ThemeSettingsQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	themeID := strings.TrimSpace(query.ID)
	if themeID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"))
		return
	}
	data, loadErr := h.loadThemeSettings(c, themeID)
	if loadErr != nil {
		pageview.FailScene(c, projectErrScene, loadErr)
		return
	}
	pageview.RenderPage(c, ThemeSettingsPageTemplate, data)
}

func (h *themeAdminHandle) loadThemeSettings(c *web.Ctx, themeID string) (*projectdto.ThemeSettingsPageResp, error) {
	ctx := c.Request().Context()
	theme, err := h.projects.GetTheme(ctx, themeID)
	if err != nil {
		return nil, err
	}
	if theme == nil {
		return nil, projectservice.ErrThemeNotFound
	}
	data := &projectdto.ThemeSettingsPageResp{
		ThemeID: theme.ID, ThemeName: theme.Name, ProjectID: theme.ProjectID,
	}

	ts, err := projectservice.ParseThemeSettings(theme.Settings)
	if err != nil {
		return nil, err
	}
	data.PColor = ts.Colors.Primary
	data.TColor = ts.Colors.Text
	data.BgColor = ts.Colors.Background
	data.SColor = ts.Colors.Surface
	data.BdColor = ts.Colors.Border
	data.FontFamily = ts.Typography.Body.FontFamily
	data.ContrastWarnings = themeContrastWarningsView(ts)
	if b, err := json.Marshal(ts); err == nil {
		data.ThemeSettingsJSON = string(b)
	}

	var s themeSettingsJSON
	if len(theme.Settings) > 0 {
		if err := json.Unmarshal(theme.Settings, &s); err != nil {
			logger.Scene("page").With("theme_id", themeID).Error(err, "解析主题结构绑定 JSON 失败")
		}
	}
	data.HeaderTemplateID = s.HeaderTemplateID
	data.FooterTemplateID = s.FooterTemplateID
	data.SlotTemplates = s.SlotTemplates
	data.AnnouncementTemplateID = s.SlotTemplates["announcement"]
	data.PopupTemplateID = s.SlotTemplates["popup"]

	if opts, oerr := h.projects.StructureTemplateOptions(ctx, theme.ProjectID); oerr != nil {
		logger.Scene("theme").With("theme_id", themeID).Error(oerr, "读取结构模板候选失败（下拉候选为空，页面其余部分照常）")
	} else {
		for _, o := range opts {
			view := projectdto.StructureTemplateOptionResp{ID: o.ID, Name: o.Name}
			if o.IsDefault {
				view.SuffixKey = projectenums.ThemeSettingsStructureCurrent
				view.SuffixFallback = "（当前生效）"
			}
			switch o.EntityType {
			case "footer":
				view.Selected = o.ID == data.FooterTemplateID
				data.FooterTemplateOptions = append(data.FooterTemplateOptions, view)
			case "announcement":
				view.Selected = o.ID == data.AnnouncementTemplateID
				data.AnnouncementTemplateOptions = append(data.AnnouncementTemplateOptions, view)
			case "popup":
				view.Selected = o.ID == data.PopupTemplateID
				data.PopupTemplateOptions = append(data.PopupTemplateOptions, view)
			case "header":
				view.Selected = o.ID == data.HeaderTemplateID
				data.HeaderTemplateOptions = append(data.HeaderTemplateOptions, view)
			}
		}
	}

	var rawSettings map[string]any
	if len(theme.Settings) > 0 {
		_ = json.Unmarshal(theme.Settings, &rawSettings)
	}
	data.Values = flattenThemeValues(rawSettings)
	data.Workbench = false
	data.MobileToolbarBuiltins = buildMobileToolbarBuiltins(ts.MobileToolbar.Items)
	data.MobileToolbarCustom = buildMobileToolbarCustom(ts.MobileToolbar.Custom)
	data.MobileToolbarIconOptions = buildMobileToolbarIconOptions()
	data.CustomFonts = buildThemeCustomFonts(ts.Typography.CustomFonts)
	if sources, serr := h.projects.ListThemeCopySources(ctx, theme.ProjectID); serr == nil {
		data.CopySources = sources
	} else {
		logger.Scene("theme").With("theme_id", themeID).Error(serr, "读取可复制主题候选失败")
	}
	return data, nil
}

func mobileToolbarBuiltinFact(key, fallback string) (string, string) {
	switch key {
	case "home":
		return projectenums.ThemeSettingsLabelMobOptHome, fallback
	case "shop":
		return projectenums.ThemeSettingsLabelMobOptShop, fallback
	case "cart":
		return projectenums.ThemeSettingsLabelMobOptCart, fallback
	case "account":
		return projectenums.ThemeSettingsLabelMobOptAccount, fallback
	case "articles":
		return projectenums.ThemeSettingsLabelMobOptArticles, fallback
	case "orders":
		return projectenums.ThemeSettingsLabelMobOptOrders, fallback
	case "search":
		return projectenums.ThemeSettingsLabelMobOptSearch, fallback
	default:
		return "", fallback
	}
}

func buildMobileToolbarBuiltins(itemsRaw string) []projectdto.MobileToolbarBuiltinOptionResp {
	checkedSet := make(map[string]bool)
	for _, k := range builder.MobileToolbarItemKeys(itemsRaw) {
		checkedSet[k] = true
	}
	defs := builder.MobileToolbarBuiltins()
	out := make([]projectdto.MobileToolbarBuiltinOptionResp, 0, len(defs))
	for _, d := range defs {
		lblKey, lblFallback := mobileToolbarBuiltinFact(d.Key, d.Fallback)
		out = append(out, projectdto.MobileToolbarBuiltinOptionResp{
			Key:           d.Key,
			Path:          d.Path,
			LabelKey:      lblKey,
			LabelFallback: lblFallback,
			DefaultOn:     d.DefaultOn,
			Checked:       checkedSet[d.Key],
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

func mobileToolbarIconFact(name string) (string, string) {
	switch name {
	case "star":
		return projectenums.ThemeSettingsLabelMobIcoStar, "星标 (star)"
	case "sparkles":
		return projectenums.ThemeSettingsLabelMobIcoSpark, "精选 (sparkles)"
	case "tag":
		return projectenums.ThemeSettingsLabelMobIcoTag, "促销标签 (tag)"
	case "gift":
		return projectenums.ThemeSettingsLabelMobIcoGift, "礼遇 (gift)"
	case "message-circle":
		return projectenums.ThemeSettingsLabelMobIcoChat, "客服消息 (message-circle)"
	case "phone":
		return projectenums.ThemeSettingsLabelMobIcoPhone, "电话 (phone)"
	case "compass":
		return projectenums.ThemeSettingsLabelMobIcoComp, "探索 (compass)"
	case "flame":
		return projectenums.ThemeSettingsLabelMobIcoFlame, "热门 (flame)"
	case "heart":
		return projectenums.ThemeSettingsLabelMobIcoHeart, "收藏 (heart)"
	case "bookmark":
		return projectenums.ThemeSettingsLabelMobIcoMark, "书签 (bookmark)"
	case "link":
		return projectenums.ThemeSettingsLabelMobIcoLink, "链接 (link)"
	case "globe":
		return projectenums.ThemeSettingsLabelMobIcoGlobe, "官网 (globe)"
	case "shield-check":
		return projectenums.ThemeSettingsLabelMobIcoShield, "保障 (shield-check)"
	case "truck":
		return projectenums.ThemeSettingsLabelMobIcoTruck, "物流 (truck)"
	default:
		return "", name
	}
}

func buildMobileToolbarIconOptions() []projectdto.MobileToolbarIconOptionResp {
	icons := builder.MobileToolbarCustomIcons()
	out := make([]projectdto.MobileToolbarIconOptionResp, 0, len(icons))
	for _, name := range icons {
		k, fb := mobileToolbarIconFact(name)
		out = append(out, projectdto.MobileToolbarIconOptionResp{
			Value:         name,
			LabelKey:      k,
			LabelFallback: fb,
		})
	}
	return out
}

func (h *themeAdminHandle) SaveThemeSettings(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.ThemeSettingsFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	id := strings.TrimSpace(form.ID)
	if id == "" {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, facing.New(projectenums.ErrThemeIDRequired))
		return
	}
	settings, err := projectservice.SaveThemeForm(c.Request().Context(), h.projects, id, form)
	if err != nil {
		var invalid *projectservice.InvalidThemeForm
		switch {
		case errors.Is(err, projectservice.ErrThemeSlotMismatch), errors.As(err, &invalid):
			pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, facing.New(projectenums.MsgThemeSettingsInvalid))
		case errors.Is(err, projectservice.ErrThemeNotFound):
			pageview.FailStatus(c, http.StatusNotFound, projectErrScene, err)
		default:
			pageview.FailScene(c, projectErrScene, err)
		}
		return
	}
	h.renderThemeSaveResult(c, h.refreshThemePages(c, id, settings))
}

func (h *themeAdminHandle) renderThemeSaveResult(c *web.Ctx, refreshStatus int) {
	if refreshStatus != 0 {
		projectJump(c, false, projectMsgOf(projectenums.MsgThemeSettingsRefreshFailed,
			"主题设置已保存，但整站页面刷新失败 —— 稍后在页面列表里重建即可，不必重填。"))
		return
	}
	projectJump(c, true, themeSettingsSavedMsg)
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

func themeContrastWarningsView(ts *builder.ThemeSettings) []projectdto.ThemeContrastWarningResp {
	warnings := builder.ThemeContrastWarnings(ts)
	if len(warnings) == 0 {
		return nil
	}
	out := make([]projectdto.ThemeContrastWarningResp, 0, len(warnings))
	for _, w := range warnings {
		out = append(out, projectdto.ThemeContrastWarningResp{Pair: w.Pair, Ratio: w.Ratio, Target: w.Target, RatioText: fmt.Sprintf("%.2f", w.Ratio), TargetText: fmt.Sprintf("%.1f", w.Target)})
	}
	return out
}
