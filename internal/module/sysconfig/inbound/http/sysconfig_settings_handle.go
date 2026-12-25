package sysconfighttp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)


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

type AdminHandle struct {
	svc               sysconfigcontract.Service
	dict              sysconfigservice.SettingsDictionary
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
	dict, ok := svc.(sysconfigservice.SettingsDictionary)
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
		if g.Key == sysconfigcontract.GroupCDN && k == sysconfigcontract.KeyCDNCFAPITokenEnc {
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

func (h *AdminHandle) APIList(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()

	groups, err := h.svc.ListGroups(ctx)
	if err != nil {
		return nil, err
	}

	safe := make([]sysconfigdto.Group, len(groups))
	for i := range groups {
		safe[i] = sanitizeGroupForAPI(groups[i])
	}

	return map[string]any{"groups": safe}, nil
}

func (h *AdminHandle) APISave(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[sysconfigdto.SetGroupReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	key := strings.TrimSpace(req.GroupKey)
	if key == "" || len(req.Data) == 0 {
		return nil, facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if req.Version <= 0 {
		return nil, facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrVersionRequired), http.StatusBadRequest)
	}
	merged, err := sysconfigservice.PrepareGroupUpdate(ctx, h.svc, h.dict, response.RequestLanguage(c), key, req.Data)
	if err != nil {
		return nil, err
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
			return nil, facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrGroupNotFound), http.StatusNotFound)
		case err.Error() == sysconfigenums.ErrInvalidParam || err.Error() == sysconfigenums.ErrVersionRequired:
			return nil, facing.WithStatus(err, http.StatusBadRequest)
		case err.Error() == sysconfigenums.ErrVersionConflict:
			return nil, facing.WithStatus(err, http.StatusConflict)
		default:
			return nil, err
		}
	}
	if res == nil {
		return web.OKMsg(sysconfigenums.MsgGroupSaved, nil), nil
	}
	return web.OKMsg(sysconfigenums.MsgGroupSaved, sanitizeGroupForAPI(*res)), nil
}

func (h *AdminHandle) SystemPage(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()

	i18nGroup, err := h.loadGroup(c, sysconfigcontract.GroupI18n)
	if err != nil {
		return nil, err
	}

	tradeGroup, err := h.loadGroup(c, sysconfigcontract.GroupTrade)
	if err != nil {
		return nil, err
	}

	langs, err := h.dict.ListDictOptions(ctx, "language")
	if err != nil {
		return nil, err
	}

	currencies, err := h.dict.ListDictOptions(ctx, "currency")
	if err != nil {
		return nil, err
	}

	countries, err := h.dict.ListCountryOptions(ctx, response.RequestLanguage(c))
	if err != nil {
		return nil, err
	}

	appearanceGroup, err := h.loadAppearanceGroup(ctx)
	if err != nil {
		return nil, err
	}

	cdnGroup, err := h.loadCDNGroup(ctx)
	if err != nil {
		return nil, err
	}

	return &sysconfigdto.SystemSettingsPageResp{
		I18N:            i18nGroup,
		Trade:           tradeGroup,
		Appearance:      appearanceGroup,
		CDN:             cdnGroup,
		LangOptions:     utils.AnySlice(langs),
		CurrencyOptions: utils.AnySlice(currencies),
		CountryOptions:  utils.AnySlice(countries),
		ModeOptions:     utils.AnySlice(sysconfigservice.SiteLangURLModes()),
	}, nil
}

// APISystemSave 接收标准表单，成功后由 Action 协议返回统一成功消息。
func (h *AdminHandle) APISystemSave(c *web.Ctx) error {
	req, err := binding.Form[sysconfigdto.SystemSaveReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	groups, err := sysconfigservice.PrepareSystemSettings(ctx, h.svc, h.dict, response.RequestLanguage(c), req)
	if err != nil {
		return err
	}

	_, err = h.svc.SetGroups(ctx, &sysconfigdto.SetGroupsReq{
		Groups:   groups,
		UpdateBy: int64(builtin.CurrentUserID(c)),
	})
	if err != nil {
		if err.Error() == sysconfigenums.ErrVersionConflict {
			return facing.WithStatus(err, http.StatusConflict)
		}
		return err
	}

	return nil
}

func (h *AdminHandle) loadAppearanceGroup(ctx context.Context) (sysconfigdto.GroupViewResp, error) {
	if ensurer, ok := h.svc.(appearanceEnsurer); ok {
		if err := ensurer.EnsureAppearanceGroup(ctx); err != nil {
			return sysconfigdto.GroupViewResp{}, err
		}
	}
	g, err := h.svc.GetGroup(ctx, sysconfigcontract.GroupAppearance)
	if err != nil {
		return sysconfigdto.GroupViewResp{}, err
	}
	if g == nil {
		return sysconfigdto.GroupViewResp{Key: sysconfigcontract.GroupAppearance, Version: 0, Data: defaultAppearanceMap()}, nil
	}
	data := defaultAppearanceMap()
	for k, v := range g.Data {
		if v != nil {
			data[k] = v
		}
	}
	return sysconfigdto.GroupViewResp{Key: g.Key, Version: g.Version, Data: data}, nil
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
