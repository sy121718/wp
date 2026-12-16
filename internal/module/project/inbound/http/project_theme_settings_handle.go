package projecthttp

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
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
	"go_wp/pkg/web/reqparams"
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

const themeSettingsFieldInvalidFallback = "这个值不合法：只能填颜色（#3d444f）、尺寸（16px）这类 CSS 值。"

// themeSettingsData 是主题设置页的渲染适配器：视图字段在 dto，
// 这里只补 pkg/view.Result 要求的状态与 no-store 语义。
type themeSettingsData struct {
	*projectdto.ThemeSettingsPageResp
}

// PageStatus 让失败重渲带上真实业务状态码（pkg/view.Result）。
// 校验失败是受控 4xx；内部错误（落库/序列化失败）仍报 500。
func (d *themeSettingsData) PageStatus() int { return d.Status }

// PageNoStore 让失败的设置页不被缓存：同一个 URL 下一次可能已是成功重渲。
func (d *themeSettingsData) PageNoStore() bool { return d.Status >= 400 }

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
	data := h.loadThemeSettings(c, themeID)
	if data == nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeNotFound, "主题不存在"))
		return
	}
	pageview.RenderPage(c, ThemeSettingsPageTemplate, data)
}

func (h *themeAdminHandle) loadThemeSettings(c *web.Ctx, themeID string) *themeSettingsData {
	ctx := c.Request().Context()
	theme, err := h.projects.GetTheme(ctx, themeID)
	if err != nil || theme == nil {
		return nil
	}
	data := &themeSettingsData{ThemeSettingsPageResp: &projectdto.ThemeSettingsPageResp{
		ThemeID: theme.ID, ThemeName: theme.Name, ProjectID: theme.ProjectID,
	}}

	ts, perr := builder.ParseThemeSettings(theme.Settings)
	if perr != nil {
		logger.Scene("page").With("theme_id", themeID).Error(perr, "解析主题设置 JSON 失败")
	} else {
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
	return data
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
	settings, err := projectservice.SaveThemeForm(c.Request().Context(), h.projects, id, form)
	if err != nil {
		h.renderThemeSaveFailure(c, id, settings, err)
		return
	}
	h.renderThemeSaveResult(c, h.refreshThemePages(c, id, settings))
}

func (h *themeAdminHandle) renderThemeSaveFailure(c *web.Ctx, id string, settings json.RawMessage, err error) {
	if id == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"))
		return
	}
	data := h.loadThemeSettings(c, id)
	if data == nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeNotFound, "主题不存在"))
		return
	}
	var invalid *projectservice.InvalidThemeForm
	switch {
	case errors.Is(err, projectservice.ErrThemeSlotMismatch):
		themeSettingsFailPage(c, data, http.StatusBadRequest,
			projectErrMsg(c, "theme", projectenums.MsgThemeSettingsInvalid, err), nil, nil)
	case errors.As(err, &invalid):
		logger.Scene("theme").With("theme_id", id).Error(err, "主题设置校验失败")
		themeSettingsFailPage(c, data, http.StatusBadRequest,
			projectMsgOf(projectenums.MsgThemeSettingsInvalid, "主题设置不合法"), invalid.Err, settings)
	default:
		themeSettingsFailPage(c, data, http.StatusInternalServerError,
			projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err), nil, settings)
	}
}

func (h *themeAdminHandle) renderThemeSaveResult(c *web.Ctx, refreshStatus int) {
	if refreshStatus != 0 {
		projectJump(c, false, projectMsgOf(projectenums.MsgThemeSettingsRefreshFailed,
			"主题设置已保存，但整站页面刷新失败 —— 稍后在页面列表里重建即可，不必重填。"))
		return
	}
	projectJump(c, true, themeSettingsSavedMsg)
}

// themeSettingsFailPage 是保存失败的唯一出口，按**发起方**给两种受控响应：
//
//   - HTMX 请求（工作台全局面板）：4xx + 共享失败片段，写基座把它写进宿主状态行，
//     正在编辑的字段不替换（输入保留由基座保证）；
//   - 普通表单提交（后台主题设置页）：4xx + 就地重渲整页，带回全部已填值与字段级错误。
//
// 以前这里无条件重渲整页且不给状态码：HTMX 拿到整页 HTML 被判非法响应，
// 非 HTMX 拿到 200 的「失败页」，两边都不是「受控 4xx + 保留输入」。
func themeSettingsFailPage(c *web.Ctx, data *themeSettingsData, status int, msg facing.Msg, fieldErr error, echoSettings json.RawMessage) {
	if reqparams.IsHXRequest(c) {
		pageview.FailStatus(c, status, "project", facing.NewMessage(msg.Key, msg.Fallback))
		return
	}
	data.Err = msg
	data.Status = status
	if len(echoSettings) > 0 {
		data.ThemeSettingsJSON = string(echoSettings)
		if ts, perr := builder.ParseThemeSettings(echoSettings); perr == nil {
			data.ContrastWarnings = themeContrastWarningsView(ts)
		}
	}
	themeSettingsEchoForm(c, data)
	data.InvalidField = themeSettingsInvalidFieldName(c, fieldErr)
	pageview.RenderPage(c, ThemeSettingsPageTemplate, data)
}

// themeSettingsEchoForm 是保存失败后的就地回显：它只决定页面上显示什么，
// 不参与落库，因此仍按原始表单区分「键缺失」与「提交了空串」（前者保留库里值）。
func themeSettingsEchoForm(c *web.Ctx, data *themeSettingsData) {
	_ = c.Request().ParseForm()
	values := c.Request().PostForm
	for path, vals := range values {
		if _, ok := data.Values[path]; ok && len(vals) > 0 {
			data.Values[path] = vals[0]
		}
	}
	// 回显只决定页面显示、不落库：values.Get 对缺失返回空串，与本函数只用值归并的语义一致。
	sentinel := values.Get("structureTemplateFields")
	data.HeaderTemplateID = projectservice.StructureTemplateFormValue(sentinel, values.Get("headerTemplateId"), data.HeaderTemplateID)
	data.FooterTemplateID = projectservice.StructureTemplateFormValue(sentinel, values.Get("footerTemplateId"), data.FooterTemplateID)
	data.AnnouncementTemplateID = projectservice.StructureTemplateFormValue(sentinel, values.Get("announcementTemplateId"), data.AnnouncementTemplateID)
	data.PopupTemplateID = projectservice.StructureTemplateFormValue(sentinel, values.Get("popupTemplateId"), data.PopupTemplateID)
	themeSettingsMarkTemplateSelected(data.HeaderTemplateOptions, data.HeaderTemplateID)
	themeSettingsMarkTemplateSelected(data.FooterTemplateOptions, data.FooterTemplateID)
	themeSettingsMarkTemplateSelected(data.AnnouncementTemplateOptions, data.AnnouncementTemplateID)
	themeSettingsMarkTemplateSelected(data.PopupTemplateOptions, data.PopupTemplateID)
	// 回显只按原始表单读静态平行数组；配不上时不改显示值（不制造假回显）。
	if slots, err := echoThemeSlotTemplates(values); err == nil && slots != nil {
		data.SlotTemplates = slots
	}
	for slot, val := range map[string]string{
		"announcement": data.AnnouncementTemplateID,
		"popup":        data.PopupTemplateID,
	} {
		if val != "" {
			if data.SlotTemplates == nil {
				data.SlotTemplates = map[string]string{}
			}
			data.SlotTemplates[slot] = val
		} else if strings.TrimSpace(sentinel) == "1" {
			delete(data.SlotTemplates, slot)
		}
	}
	if strings.TrimSpace(values.Get("mobileToolbarFields")) == "1" {
		checked := make(map[string]bool)
		for _, k := range values["mobileToolbarBuiltin"] {
			if trimmed := strings.TrimSpace(k); trimmed != "" {
				checked[trimmed] = true
			}
		}
		for i := range data.MobileToolbarBuiltins {
			data.MobileToolbarBuiltins[i].Checked = checked[data.MobileToolbarBuiltins[i].Key]
		}
		if items, err := projectservice.MobileToolbarCustomFormValues(
			values["mobileToolbarCustomLabel"],
			values["mobileToolbarCustomURL"],
			values["mobileToolbarCustomIcon"],
		); err == nil {
			data.MobileToolbarCustom = buildMobileToolbarCustom(items)
		}
	}
}

func themeSettingsMarkTemplateSelected(options []projectdto.StructureTemplateOptionResp, current string) {
	for i := range options {
		options[i].Selected = options[i].ID == current
	}
}

func themeSettingsQuotedValue(msg string) (string, bool) {
	i := strings.LastIndex(msg, `: "`)
	if i < 0 || !strings.HasSuffix(msg, `"`) || len(msg)-i < 4 {
		return "", false
	}
	v, err := strconv.Unquote(msg[i+2:])
	if err != nil {
		return "", false
	}
	return v, true
}

func echoThemeSlotTemplates(values url.Values) (map[string]string, error) {
	slots, ids := values["slotTemplateSlot"], values["slotTemplateID"]
	if len(slots) == 0 && len(ids) == 0 {
		return nil, nil
	}
	if len(slots) != len(ids) {
		return nil, projectservice.ErrThemeSlotMismatch
	}
	out := make(map[string]string, len(slots))
	for i, raw := range slots {
		slot := strings.TrimSpace(raw)
		if !projectservice.ValidThemeSlotName(slot) {
			return nil, projectservice.ErrThemeSlotMismatch
		}
		out[slot] = strings.TrimSpace(ids[i])
	}
	return out, nil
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

func themeSettingsInvalidFieldName(c *web.Ctx, err error) string {
	if err == nil {
		return ""
	}
	bad, ok := themeSettingsQuotedValue(err.Error())
	if !ok {
		return ""
	}
	_ = c.Request().ParseForm()
	for key, vals := range c.Request().PostForm {
		if !strings.Contains(key, ".") {
			continue
		}
		for _, v := range vals {
			if v == bad || strings.TrimSpace(v) == bad {
				return key
			}
		}
	}
	return ""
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
