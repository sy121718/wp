package sysconfighttp

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"go_wp/internal/middleware/builtin"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	SystemSettingsPageTemplate = "admin/system/settings"

	groupI18N       = "i18n"
	groupTrade      = "trade"
	groupAppearance = "appearance"
)

var i18nEditableKeys = []string{"default_lang", "site_lang_url_mode"}
var tradeEditableKeys = []string{"default_country", "default_currency"}
var appearanceEditableKeys = []string{"theme_mode", "theme_palette", "custom_primary", "login_preset", "login_style", "brand_domain"}

var siteLangURLModeValues = []string{"default_plain", "all_prefix", "off"}
var appearanceModeValues = []string{"light", "dark", "system"}
var appearancePaletteValues = []string{"mono", "olive", "cobalt", "amber", "violet", "custom"}
var appearancePresetValues = []string{"orbit", "prism", "contour", "blocks", "wings"}
var appearanceStyleValues = []string{"dither", "ascii"}
var appearanceHexPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type appearanceEnsurer interface {
	EnsureAppearanceGroup(ctx context.Context) error
}

func defaultAppearanceMap() map[string]any {
	return map[string]any{
		"theme_mode":     "light",
		"theme_palette":  "mono",
		"custom_primary": "",
		"login_preset":   "orbit",
		"login_style":    "dither",
		"brand_domain":   "kilnea.com",
	}
}

type dictReader interface {
	ListDictOptions(ctx context.Context, dictType string) ([]sysconfigdto.DictOption, error)
	ListCountryOptions(ctx context.Context, lang string) ([]sysconfigdto.CountryOption, error)
}

type AdminHandle struct {
	svc               sysconfigcontract.Service
	dict              dictReader
	diag              sysconfigcontract.DiagnosticsReader
	captureTrace      func(reason string) (string, error)
	superAdminChecker func(ctx context.Context, uid uint64) (bool, error)
}

// SetSuperAdminChecker 注入超管判定函数（默认查 auth.GetUserSession 的 IsAdmin==1）。
func (h *AdminHandle) SetSuperAdminChecker(fn func(ctx context.Context, uid uint64) (bool, error)) {
	if h != nil {
		h.superAdminChecker = fn
	}
}

// SetTraceCapture 注入受冷却保护的黑匣子抓拍函数（仅由装配层对超管开放触发）。
func (h *AdminHandle) SetTraceCapture(fn func(reason string) (string, error)) {
	if h != nil {
		h.captureTrace = fn
	}
}

// NewAdminHandle 接配置服务；诊断读口由组合根接线，未接线时诊断页显示 not_enabled。
func NewAdminHandle(svc sysconfigcontract.Service, diag ...sysconfigcontract.DiagnosticsReader) *AdminHandle {
	dict, ok := svc.(dictReader)
	if !ok {
		panic("sysconfig: 注入的服务未实现字典读取口（ListDictOptions / ListCountryOptions）")
	}
	h := &AdminHandle{svc: svc, dict: dict}
	if len(diag) > 0 {
		h.diag = diag[0]
	}
	return h
}

func sanitizeGroupForAPI(g sysconfigdto.Group) sysconfigdto.Group {
	out := g
	if len(g.Data) == 0 {
		return out
	}
	clean := make(map[string]any, len(g.Data))
	for k, v := range g.Data {
		low := strings.ToLower(strings.TrimSpace(k))
		if g.Key == groupCDN && k == sysconfigcontract.KeyCDNCFAPITokenEnc {
			s, _ := v.(string)
			clean["cf_has_token"] = strings.TrimSpace(s) != ""
			continue
		}
		if strings.HasSuffix(low, "_enc") {
			continue
		}
		clean[k] = v
	}
	out.Data = clean
	return out
}

func (h *AdminHandle) APIList(c *web.Ctx) {
	groups, err := h.svc.ListGroups(c.Request().Context())
	if err != nil {
		status := http.StatusInternalServerError
		if response.IsBusinessError(err) {
			status = http.StatusBadRequest
		}
		pageview.FailStatus(c, status, "sysconfig", err)
		return
	}
	safe := make([]sysconfigdto.Group, len(groups))
	for i := range groups {
		safe[i] = sanitizeGroupForAPI(groups[i])
	}
	response.Success(c, map[string]any{"groups": safe})
}

func (h *AdminHandle) APISave(c *web.Ctx) {
	req, err := binding.ParseJSON[sysconfigdto.SetGroupReq](c)
	if err != nil {
		pageview.FailParam(c, "sysconfig")
		return
	}
	ctx := c.Request().Context()
	key := strings.TrimSpace(req.GroupKey)
	if key == "" || len(req.Data) == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "sysconfig", sysconfigenums.Err(sysconfigenums.ErrInvalidParam))
		return
	}
	if req.Version <= 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "sysconfig", sysconfigenums.Err(sysconfigenums.ErrVersionRequired))
		return
	}
	merged, status, verr := h.validateAndMergeAPIGroup(c, key, req.Data)
	if verr != nil {
		pageview.FailStatus(c, status, "sysconfig", verr)
		return
	}
	saveReq := &sysconfigdto.SetGroupReq{
		GroupKey: key,
		Data:     merged,
		Version:  req.Version,
		UpdateBy: int64(builtin.CurrentUserID(c)),
	}
	res, err := h.svc.SetGroup(ctx, saveReq)
	if err != nil {
		switch {
		case errors.Is(err, sysconfigcontract.ErrGroupNotFound):
			pageview.FailStatus(c, http.StatusNotFound, "sysconfig", sysconfigenums.Err(sysconfigenums.ErrGroupNotFound))
		case err.Error() == sysconfigenums.ErrInvalidParam || err.Error() == sysconfigenums.ErrVersionRequired:
			pageview.FailStatus(c, http.StatusBadRequest, "sysconfig", err)
		default:
			pageview.FailStatus(c, http.StatusConflict, "sysconfig", err)
		}
		return
	}
	if res != nil {
		safe := sanitizeGroupForAPI(*res)
		res = &safe
	}
	response.SuccessWithMessage(c, sysconfigenums.MsgGroupSaved, res)
}

func (h *AdminHandle) validateAndMergeAPIGroup(c *web.Ctx, groupKey string, raw map[string]any) (map[string]any, int, error) {
	ctx := c.Request().Context()
	var editable []string
	switch groupKey {
	case groupI18N:
		editable = i18nEditableKeys
	case groupTrade:
		editable = tradeEditableKeys
	case groupAppearance:
		editable = appearanceEditableKeys
	case groupCDN:
		editable = []string{"edge_max_age", "cf_enabled", "cf_api_token", "cf_clear_token", "cf_zone_id", "cf_zone_map", "cf_scheme", "cf_debounce"}
	default:
		return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
	}
	allowed := make(map[string]bool, len(editable))
	for _, k := range editable {
		allowed[k] = true
	}
	for k := range raw {
		if !allowed[k] {
			return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
		}
	}
	cur, err := h.svc.GetGroup(ctx, groupKey)
	if err != nil {
		if errors.Is(err, sysconfigcontract.ErrGroupNotFound) {
			return nil, http.StatusNotFound, sysconfigenums.Err(sysconfigenums.ErrGroupNotFound)
		}
		return nil, http.StatusInternalServerError, err
	}
	strVal := func(k string) (string, bool) {
		v, ok := raw[k]
		if !ok {
			return "", false
		}
		s, ok := v.(string)
		if !ok {
			return "", true
		}
		return strings.TrimSpace(s), true
	}
	checkStringFields := func(keys []string) (map[string]string, error) {
		out := make(map[string]string, len(keys))
		for _, k := range keys {
			v, exists := raw[k]
			if !exists {
				continue
			}
			s, ok := v.(string)
			if !ok {
				return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
			}
			out[k] = strings.TrimSpace(s)
		}
		return out, nil
	}
	switch groupKey {
	case groupI18N:
		vals, serr := checkStringFields(i18nEditableKeys)
		if serr != nil {
			return nil, http.StatusBadRequest, serr
		}
		curLang, _ := cur.Data["default_lang"].(string)
		curMode, _ := cur.Data["site_lang_url_mode"].(string)
		lang := curLang
		if v, ok := vals["default_lang"]; ok {
			lang = v
		}
		mode := curMode
		if v, ok := vals["site_lang_url_mode"]; ok {
			mode = v
		}
		if lang == "" || !contains(siteLangURLModeValues, mode) {
			return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
		}
		if _, ok := vals["default_lang"]; ok {
			langs, derr := h.dict.ListDictOptions(ctx, "language")
			if derr != nil {
				return nil, http.StatusInternalServerError, derr
			}
			if !hasCode(langs, lang) {
				return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.AdminSystemErrLangUnknown)
			}
		}
		return mergeGroup(cur.Data, i18nEditableKeys, vals), http.StatusOK, nil
	case groupTrade:
		vals, serr := checkStringFields(tradeEditableKeys)
		if serr != nil {
			return nil, http.StatusBadRequest, serr
		}
		if country, ok := vals["default_country"]; ok {
			if country == "" {
				return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
			}
			countries, derr := h.dict.ListCountryOptions(ctx, response.RequestLanguage(c))
			if derr != nil {
				return nil, http.StatusInternalServerError, derr
			}
			if !hasCode2(countries, country) {
				return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.AdminSystemErrCountryUnknown)
			}
		}
		if currency, ok := vals["default_currency"]; ok {
			if currency == "" {
				return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
			}
			currencies, derr := h.dict.ListDictOptions(ctx, "currency")
			if derr != nil {
				return nil, http.StatusInternalServerError, derr
			}
			if !hasCode(currencies, currency) {
				return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.AdminSystemErrCurrencyUnknown)
			}
		}
		return mergeGroup(cur.Data, tradeEditableKeys, vals), http.StatusOK, nil
	case groupAppearance:
		vals, serr := checkStringFields(appearanceEditableKeys)
		if serr != nil {
			return nil, http.StatusBadRequest, serr
		}
		tmp := &sysconfigdto.SystemSaveReq{
			ThemeMode:     pickOrCurrent(vals, cur.Data, "theme_mode"),
			ThemePalette:  pickOrCurrent(vals, cur.Data, "theme_palette"),
			CustomPrimary: pickOrCurrent(vals, cur.Data, "custom_primary"),
			LoginPreset:   pickOrCurrent(vals, cur.Data, "login_preset"),
			LoginStyle:    pickOrCurrent(vals, cur.Data, "login_style"),
			BrandDomain:   pickOrCurrent(vals, cur.Data, "brand_domain"),
		}
		norm, verr := validateAppearanceInput(tmp)
		if verr != nil {
			return nil, http.StatusBadRequest, verr
		}
		return mergeGroup(cur.Data, appearanceEditableKeys, norm), http.StatusOK, nil
	case groupCDN:
		for k, v := range raw {
			if _, ok := v.(string); !ok {
				return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
			}
			_ = k
		}
		tmp := &sysconfigdto.SystemSaveReq{
			CDNEdgeMaxAge:   pickStringOrCurrent(strVal, cur.Data, "edge_max_age"),
			CDNCFEnabled:    pickStringOrCurrent(strVal, cur.Data, "cf_enabled"),
			CDNCFZoneID:     pickStringOrCurrent(strVal, cur.Data, "cf_zone_id"),
			CDNCFZoneMap:    pickStringOrCurrent(strVal, cur.Data, "cf_zone_map"),
			CDNCFScheme:     pickStringOrCurrent(strVal, cur.Data, "cf_scheme"),
			CDNCFDebounce:   pickStringOrCurrent(strVal, cur.Data, "cf_debounce"),
			CDNCFAPIToken:   firstString(raw, "cf_api_token"),
			CDNCFClearToken: firstString(raw, "cf_clear_token"),
		}
		norm, status, verr := h.buildCDNValues(tmp, cur.Data)
		if verr != nil {
			return nil, status, verr
		}
		return mergeGroup(cur.Data, cdnEditableKeys, norm), http.StatusOK, nil
	default:
		return nil, http.StatusBadRequest, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
	}
}

func pickOrCurrent(overrides map[string]string, cur map[string]any, key string) string {
	if v, ok := overrides[key]; ok {
		return v
	}
	s, _ := cur[key].(string)
	return strings.TrimSpace(s)
}

func pickStringOrCurrent(strVal func(string) (string, bool), cur map[string]any, key string) string {
	if v, ok := strVal(key); ok {
		return v
	}
	s, _ := cur[key].(string)
	return strings.TrimSpace(s)
}

func firstString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func (h *AdminHandle) SystemPage(c *web.Ctx) {
	ctx := c.Request().Context()
	i18nGroup, err := h.loadGroup(c, groupI18N)
	if err != nil {
		pageview.FailScene(c, "sysconfig", err)
		return
	}
	tradeGroup, err := h.loadGroup(c, groupTrade)
	if err != nil {
		pageview.FailScene(c, "sysconfig", err)
		return
	}
	langs, err := h.dict.ListDictOptions(ctx, "language")
	if err != nil {
		pageview.FailScene(c, "sysconfig", err)
		return
	}
	currencies, err := h.dict.ListDictOptions(ctx, "currency")
	if err != nil {
		pageview.FailScene(c, "sysconfig", err)
		return
	}
	countries, err := h.dict.ListCountryOptions(ctx, response.RequestLanguage(c))
	if err != nil {
		pageview.FailScene(c, "sysconfig", err)
		return
	}
	pageview.RenderPage(c, SystemSettingsPageTemplate, &sysconfigdto.SystemSettingsPageResp{
		I18N:            i18nGroup,
		Trade:           tradeGroup,
		Appearance:      h.loadAppearanceGroup(ctx),
		CDN:             h.loadCDNGroup(ctx),
		LangOptions:     utils.AnySlice(langs),
		CurrencyOptions: utils.AnySlice(currencies),
		CountryOptions:  utils.AnySlice(countries),
		ModeOptions:     utils.AnySlice(siteLangURLModeValues),
	})
}

// APISystemSave 接收标准表单，成功后由 Jet 返回统一成功片段。
func (h *AdminHandle) APISystemSave(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[sysconfigdto.SystemSaveReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "sysconfig", err)
		return
	}
	ctx := c.Request().Context()
	if status, verr := h.validateOptions(c, strings.TrimSpace(req.DefaultLang), strings.TrimSpace(req.SiteLangURLMode), strings.TrimSpace(req.DefaultCountry), strings.TrimSpace(req.DefaultCurrency)); verr != nil {
		pageview.FailStatus(c, status, "sysconfig", verr)
		return
	}

	saveInputs, status, aerr := h.buildSaveGroupInputs(ctx, req)
	if aerr != nil {
		pageview.FailStatus(c, status, "sysconfig", aerr)
		return
	}

	groups, gerr := h.mergeSaveGroups(c, saveInputs)
	if gerr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "sysconfig", gerr)
		return
	}

	if _, err := h.svc.SetGroups(ctx, &sysconfigdto.SetGroupsReq{
		Groups:   groups,
		UpdateBy: int64(builtin.CurrentUserID(c)),
	}); err != nil {
		status := http.StatusInternalServerError
		if response.IsBusinessError(err) {
			status = http.StatusConflict
		}
		pageview.FailStatus(c, status, "sysconfig", err)
		return
	}
	pageview.Success(c)
}

// saveGroupInput 是保存时每个分组要合并的可编辑字段。
type saveGroupInput struct {
	version int64
	values  map[string]string
}

// mergeSaveGroups 读出各分组当前数据，再把本次可编辑字段合并进去。
// 顺序固定（i18n → trade），保证同一请求的写入顺序与登记顺序一致。
func (h *AdminHandle) mergeSaveGroups(c *web.Ctx, inputs map[string]saveGroupInput) ([]sysconfigdto.SetGroupReq, error) {
	order := []struct {
		key      string
		editable []string
	}{
		{groupI18N, i18nEditableKeys},
		{groupTrade, tradeEditableKeys},
		{groupAppearance, appearanceEditableKeys},
		{groupCDN, cdnEditableKeys},
	}
	out := make([]sysconfigdto.SetGroupReq, 0, len(order))
	for _, g := range order {
		in, ok := inputs[g.key]
		if !ok {
			continue
		}
		group, err := h.loadGroup(c, g.key)
		if err != nil {
			return nil, err
		}
		out = append(out, sysconfigdto.SetGroupReq{
			GroupKey: g.key, Version: in.version,
			Data: mergeGroup(group.Data, g.editable, in.values),
		})
	}
	return out, nil
}

func (h *AdminHandle) buildSaveGroupInputs(ctx context.Context, req *sysconfigdto.SystemSaveReq) (map[string]saveGroupInput, int, error) {
	saveInputs := map[string]saveGroupInput{
		groupI18N:  {version: req.I18NVersion, values: map[string]string{"default_lang": strings.TrimSpace(req.DefaultLang), "site_lang_url_mode": strings.TrimSpace(req.SiteLangURLMode)}},
		groupTrade: {version: req.TradeVersion, values: map[string]string{"default_country": strings.TrimSpace(req.DefaultCountry), "default_currency": strings.TrimSpace(req.DefaultCurrency)}},
	}
	// 外观与 CDN 分组为可选提交（旧测试或外部表单只交 i18n/trade 时保持兼容）。
	if status, err := h.attachAppearanceSaveInput(ctx, req, saveInputs); err != nil {
		return nil, status, err
	}
	status, err := h.attachCDNSaveInput(ctx, req, saveInputs)
	return saveInputs, status, err
}

func (h *AdminHandle) attachAppearanceSaveInput(ctx context.Context, req *sysconfigdto.SystemSaveReq, saveInputs map[string]saveGroupInput) (int, error) {
	if !hasAppearanceInput(req) {
		return 0, nil
	}
	aVals, verr := validateAppearanceInput(req)
	if verr != nil {
		return http.StatusBadRequest, verr
	}
	if cur, cerr := h.svc.GetGroup(ctx, groupAppearance); cerr == nil && cur != nil && stringMapMatchesCurrent(cur.Data, appearanceEditableKeys, aVals) {
		return 0, nil
	}
	if req.AppearanceVersion <= 0 {
		return http.StatusBadRequest, facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrVersionRequired), http.StatusBadRequest)
	}
	saveInputs[groupAppearance] = saveGroupInput{version: req.AppearanceVersion, values: aVals}
	return 0, nil
}

func stringMapMatchesCurrent(cur map[string]any, keys []string, next map[string]string) bool {
	for _, k := range keys {
		cv, _ := cur[k].(string)
		if strings.TrimSpace(cv) != strings.TrimSpace(next[k]) {
			return false
		}
	}
	return true
}

func (h *AdminHandle) loadAppearanceGroup(ctx context.Context) sysconfigdto.GroupViewResp {
	if ensurer, ok := h.svc.(appearanceEnsurer); ok {
		_ = ensurer.EnsureAppearanceGroup(ctx)
	}
	g, err := h.svc.GetGroup(ctx, groupAppearance)
	if err != nil || g == nil {
		return sysconfigdto.GroupViewResp{Key: groupAppearance, Version: 0, Data: defaultAppearanceMap()}
	}
	data := defaultAppearanceMap()
	for k, v := range g.Data {
		if v != nil {
			data[k] = v
		}
	}
	return sysconfigdto.GroupViewResp{Key: g.Key, Version: g.Version, Data: data}
}

func hasAppearanceInput(req *sysconfigdto.SystemSaveReq) bool {
	if req == nil {
		return false
	}
	return req.AppearanceVersion > 0 ||
		strings.TrimSpace(req.ThemeMode) != "" ||
		strings.TrimSpace(req.ThemePalette) != "" ||
		strings.TrimSpace(req.CustomPrimary) != "" ||
		strings.TrimSpace(req.LoginPreset) != "" ||
		strings.TrimSpace(req.LoginStyle) != "" ||
		strings.TrimSpace(req.BrandDomain) != ""
}

func validateAppearanceInput(req *sysconfigdto.SystemSaveReq) (map[string]string, error) {
	mode := strings.TrimSpace(req.ThemeMode)
	if mode == "" {
		mode = "light"
	}
	pal := strings.TrimSpace(req.ThemePalette)
	if pal == "" {
		pal = "mono"
	}
	customHex := strings.ToLower(strings.TrimSpace(req.CustomPrimary))
	preset := strings.TrimSpace(req.LoginPreset)
	if preset == "" {
		preset = "orbit"
	}
	style := strings.TrimSpace(req.LoginStyle)
	if style == "" {
		style = "dither"
	}
	domain := strings.TrimSpace(req.BrandDomain)
	if len([]rune(domain)) > 60 {
		return nil, facing.WithStatus(facing.New(sysconfigenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if !contains(appearanceModeValues, mode) ||
		!contains(appearancePaletteValues, pal) ||
		!contains(appearancePresetValues, preset) ||
		!contains(appearanceStyleValues, style) ||
		(customHex != "" && !appearanceHexPattern.MatchString(customHex)) ||
		(pal == "custom" && customHex == "") {
		return nil, facing.WithStatus(facing.New(sysconfigenums.ErrInvalidParam), http.StatusBadRequest)
	}
	return map[string]string{
		"theme_mode":     mode,
		"theme_palette":  pal,
		"custom_primary": customHex,
		"login_preset":   preset,
		"login_style":    style,
		"brand_domain":   domain,
	}, nil
}

func (h *AdminHandle) loadGroup(c *web.Ctx, key string) (sysconfigdto.GroupViewResp, error) {
	ctx := c.Request().Context()
	g, err := h.svc.GetGroup(ctx, key)
	if err != nil {
		if errors.Is(err, sysconfigcontract.ErrGroupNotFound) {
			return sysconfigdto.GroupViewResp{Key: key, Data: map[string]any{}},
				facing.WithStatus(facing.New(sysconfigenums.AdminSystemGroupMissing), http.StatusInternalServerError)
		}
		return sysconfigdto.GroupViewResp{Key: key, Data: map[string]any{}}, err
	}
	return sysconfigdto.GroupViewResp{Key: g.Key, Version: g.Version, Data: g.Data}, nil
}

func mergeGroup(current map[string]any, editable []string, values map[string]string) map[string]any {
	merged := make(map[string]any, len(current)+len(editable))
	for k, v := range current {
		merged[k] = v
	}
	for _, k := range editable {
		if v, ok := values[k]; ok {
			merged[k] = v
		}
	}
	return merged
}

// validateOptions 只用业务错误事实回答：状态码与词条 key 都在事实里，
// 成品文案由共享失败出口按请求语言取。
func (h *AdminHandle) validateOptions(c *web.Ctx, lang, mode, country, currency string) (int, error) {
	ctx := c.Request().Context()
	if lang == "" || country == "" || currency == "" || !contains(siteLangURLModeValues, mode) {
		return http.StatusBadRequest, facing.WithStatus(facing.New(sysconfigenums.ErrInvalidParam), http.StatusBadRequest)
	}
	langs, err := h.dict.ListDictOptions(ctx, "language")
	if err != nil {
		return http.StatusInternalServerError, err
	}
	if !hasCode(langs, lang) {
		return http.StatusBadRequest, facing.WithStatus(facing.New(sysconfigenums.AdminSystemErrLangUnknown), http.StatusBadRequest)
	}
	currencies, err := h.dict.ListDictOptions(ctx, "currency")
	if err != nil {
		return http.StatusInternalServerError, err
	}
	if !hasCode(currencies, currency) {
		return http.StatusBadRequest, facing.WithStatus(facing.New(sysconfigenums.AdminSystemErrCurrencyUnknown), http.StatusBadRequest)
	}
	countries, err := h.dict.ListCountryOptions(ctx, response.RequestLanguage(c))
	if err != nil {
		return http.StatusInternalServerError, err
	}
	if !hasCode2(countries, country) {
		return http.StatusBadRequest, facing.WithStatus(facing.New(sysconfigenums.AdminSystemErrCountryUnknown), http.StatusBadRequest)
	}
	return http.StatusOK, nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func hasCode(opts []sysconfigdto.DictOption, code string) bool {
	for _, o := range opts {
		if o.Code == code {
			return true
		}
	}
	return false
}

func hasCode2(opts []sysconfigdto.CountryOption, code string) bool {
	for _, o := range opts {
		if o.Code == code {
			return true
		}
	}
	return false
}
