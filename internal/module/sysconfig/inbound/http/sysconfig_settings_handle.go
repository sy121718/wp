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
	svc          sysconfigcontract.Service
	dict         dictReader
	diag         sysconfigcontract.DiagnosticsReader
	captureTrace func(reason string) (string, error)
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
	response.Success(c, map[string]any{"groups": groups})
}

func (h *AdminHandle) APISave(c *web.Ctx) {
	req, err := binding.ParseJSON[sysconfigdto.SetGroupReq](c)
	if err != nil {
		pageview.FailParam(c, "sysconfig")
		return
	}
	req.UpdateBy = int64(builtin.CurrentUserID(c))
	res, err := h.svc.SetGroup(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusConflict, "sysconfig", err)
		return
	}
	response.SuccessWithMessage(c, sysconfigenums.MsgGroupSaved, res)
}

func (h *AdminHandle) SystemPage(c *web.Ctx) {
	ctx := c.Request().Context()
	i18nGroup, errText := h.loadGroup(c, groupI18N)
	tradeGroup, terr := h.loadGroup(c, groupTrade)
	if errText == "" && terr != "" {
		errText = terr
	}
	appearanceGroup := h.loadAppearanceGroup(ctx)
	cdnGroup := h.loadCDNGroup(ctx)
	langs, lerr := h.dict.ListDictOptions(ctx, "language")
	currencies, cerr := h.dict.ListDictOptions(ctx, "currency")
	countries, coerr := h.dict.ListCountryOptions(ctx, response.RequestLanguage(c))
	if errText == "" {
		switch {
		case lerr != nil:
			errText = response.MessageOf(c, "sysconfig", lerr)
		case cerr != nil:
			errText = response.MessageOf(c, "sysconfig", cerr)
		case coerr != nil:
			errText = response.MessageOf(c, "sysconfig", coerr)
		}
	}
	pageview.RenderPage(c, SystemSettingsPageTemplate, &sysconfigdto.SystemSettingsPageResp{
		I18N:            i18nGroup,
		Trade:           tradeGroup,
		Appearance:      appearanceGroup,
		CDN:             cdnGroup,
		LangOptions:     utils.AnySlice(langs),
		CurrencyOptions: utils.AnySlice(currencies),
		CountryOptions:  utils.AnySlice(countries),
		ModeOptions:     utils.AnySlice(siteLangURLModeValues),
		LoadErr:         errText,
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
		group, err := h.loadGroupErr(c, g.key)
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
	ver := req.AppearanceVersion
	if ver <= 0 {
		if ensurer, ok := h.svc.(appearanceEnsurer); ok {
			if err := ensurer.EnsureAppearanceGroup(ctx); err != nil {
				return http.StatusInternalServerError, err
			}
		}
		ag, aerr := h.svc.GetGroup(ctx, groupAppearance)
		if aerr != nil {
			return http.StatusInternalServerError, aerr
		}
		ver = ag.Version
	}
	saveInputs[groupAppearance] = saveGroupInput{version: ver, values: aVals}
	return 0, nil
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

// loadGroup 是读取链路：页面数据里的 LoadErr 需要成品文案（JSON 出口取词）。
func (h *AdminHandle) loadGroup(c *web.Ctx, key string) (sysconfigdto.GroupViewResp, string) {
	view, err := h.loadGroupErr(c, key)
	if err == nil {
		return view, ""
	}
	return view, response.MsgText(c, facing.Msg{Key: facingKeyOf(err), Fallback: ""})
}

// facingKeyOf 取错误事实的 key；非业务错误交给归口。
func facingKeyOf(err error) string {
	if fact, ok := facing.FactOf(err); ok && fact.Business {
		return fact.Key
	}
	return response.InternalKey
}

// loadGroupErr 在保存链路里返回错误事实；调用方交共享失败出口取词。
func (h *AdminHandle) loadGroupErr(c *web.Ctx, key string) (sysconfigdto.GroupViewResp, error) {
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
