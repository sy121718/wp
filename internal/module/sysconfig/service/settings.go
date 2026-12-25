package sysconfigservice

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	"go_wp/pkg/facing"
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

var aiEditableKeys = []string{"default_home_tab", "seo_default_mode", "seo_external_paid_enabled", "max_auto_revisions"}
var aiHomeTabValues = []string{"overview", "ai", "last"}
var aiSEOModeValues = []string{"fast", "standard", "deep"}

// AIWorkbenchDefaults 读取系统级 AI 工作台与 SEO 默认策略，缺省回退至任务书建议值。
func (s *Service) AIWorkbenchDefaults(ctx context.Context) (sysconfigcontract.AIWorkbenchDefaults, error) {
	out := sysconfigcontract.AIWorkbenchDefaults{
		DefaultHomeTab:         "overview",
		SEODefaultMode:         "standard",
		SEOExternalPaidEnabled: false,
		MaxAutoRevisions:       3,
	}
	if s == nil {
		return out, nil
	}
	g, err := s.GetGroup(ctx, sysconfigcontract.GroupAI)
	if err != nil {
		return out, nil
	}
	if v, ok := g.Data[sysconfigcontract.KeyAIDefaultHomeTab].(string); ok && slices.Contains(aiHomeTabValues, strings.TrimSpace(v)) {
		out.DefaultHomeTab = strings.TrimSpace(v)
	}
	if v, ok := g.Data[sysconfigcontract.KeyAISEODefaultMode].(string); ok && slices.Contains(aiSEOModeValues, strings.TrimSpace(v)) {
		out.SEODefaultMode = strings.TrimSpace(v)
	}
	if v, ok := g.Data[sysconfigcontract.KeyAISEOExternalPaidEnabled].(string); ok {
		out.SEOExternalPaidEnabled = strings.TrimSpace(v) == "true"
	} else if b, ok := g.Data[sysconfigcontract.KeyAISEOExternalPaidEnabled].(bool); ok {
		out.SEOExternalPaidEnabled = b
	}
	if v, ok := g.Data[sysconfigcontract.KeyAIMaxAutoRevisions].(string); ok {
		if n, perr := strconv.Atoi(strings.TrimSpace(v)); perr == nil && n >= 1 && n <= 10 {
			out.MaxAutoRevisions = n
		}
	} else if f, ok := g.Data[sysconfigcontract.KeyAIMaxAutoRevisions].(float64); ok && int(f) >= 1 && int(f) <= 10 {
		out.MaxAutoRevisions = int(f)
	}
	return out, nil
}

var cdnEditableKeys = []string{
	"edge_max_age", "cf_enabled", "cf_api_token_enc",
	"cf_zone_id", "cf_zone_map", "cf_scheme", "cf_debounce",
}

// SettingsDictionary 提供设置读写共用的语言、币种与国家字典。
type SettingsDictionary interface {
	ListDictOptions(ctx context.Context, dictType string) ([]sysconfigdto.DictOption, error)
	ListCountryOptions(ctx context.Context, lang string) ([]sysconfigdto.CountryOption, error)
}

func SiteLangURLModes() []string { return slices.Clone(siteLangURLModeValues) }

// PrepareGroupUpdate 只允许修改开放字段，保留未提交的值和独立维护的密文。
func PrepareGroupUpdate(ctx context.Context, svc sysconfigcontract.ConfigReader, dict SettingsDictionary, language, key string, raw map[string]any) (map[string]any, error) {
	var editable []string
	switch key {
	case sysconfigcontract.GroupI18n:
		editable = i18nEditableKeys
	case sysconfigcontract.GroupTrade:
		editable = tradeEditableKeys
	case sysconfigcontract.GroupAppearance:
		editable = appearanceEditableKeys
	case sysconfigcontract.GroupCDN:
		editable = []string{"edge_max_age", "cf_enabled", "cf_api_token", "cf_clear_token", "cf_zone_id", "cf_zone_map", "cf_scheme", "cf_debounce"}
	case sysconfigcontract.GroupAI:
		editable = aiEditableKeys
	default:
		return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
	}
	vals := make(map[string]string, len(raw))
	for k, v := range raw {
		value, ok := v.(string)
		if !ok || !slices.Contains(editable, k) {
			return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
		}
		vals[k] = strings.TrimSpace(value)
	}
	cur, err := svc.GetGroup(ctx, key)
	if errors.Is(err, sysconfigcontract.ErrGroupNotFound) {
		return nil, facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrGroupNotFound), http.StatusNotFound)
	}
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusInternalServerError)
	}
	switch key {
	case sysconfigcontract.GroupI18n:
		if pickOrCurrent(vals, cur.Data, "default_lang") == "" || !slices.Contains(siteLangURLModeValues, pickOrCurrent(vals, cur.Data, "site_lang_url_mode")) {
			return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
		}
		fallthrough
	case sysconfigcontract.GroupTrade:
		if err := validateOptions(ctx, dict, language, vals); err != nil {
			return nil, err
		}
	case sysconfigcontract.GroupAI:
		if v := pickOrCurrent(vals, cur.Data, sysconfigcontract.KeyAIDefaultHomeTab); v != "" && !slices.Contains(aiHomeTabValues, v) {
			return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
		}
		if v := pickOrCurrent(vals, cur.Data, sysconfigcontract.KeyAISEODefaultMode); v != "" && !slices.Contains(aiSEOModeValues, v) {
			return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
		}
		if v := pickOrCurrent(vals, cur.Data, sysconfigcontract.KeyAISEOExternalPaidEnabled); v != "" && v != "true" && v != "false" {
			return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
		}
		if v := pickOrCurrent(vals, cur.Data, sysconfigcontract.KeyAIMaxAutoRevisions); v != "" {
			n, perr := strconv.Atoi(v)
			if perr != nil || n < 1 || n > 10 {
				return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
			}
		}
	case sysconfigcontract.GroupAppearance:
		tmp := &sysconfigdto.SystemSaveReq{
			ThemeMode:     pickOrCurrent(vals, cur.Data, "theme_mode"),
			ThemePalette:  pickOrCurrent(vals, cur.Data, "theme_palette"),
			CustomPrimary: pickOrCurrent(vals, cur.Data, "custom_primary"),
			LoginPreset:   pickOrCurrent(vals, cur.Data, "login_preset"),
			LoginStyle:    pickOrCurrent(vals, cur.Data, "login_style"),
			BrandDomain:   pickOrCurrent(vals, cur.Data, "brand_domain"),
		}

		vals, err = validateAppearanceInput(tmp)
	case sysconfigcontract.GroupCDN:
		tmp := &sysconfigdto.SystemSaveReq{
			CDNEdgeMaxAge:   pickOrCurrent(vals, cur.Data, "edge_max_age"),
			CDNCFEnabled:    pickOrCurrent(vals, cur.Data, "cf_enabled"),
			CDNCFZoneID:     pickOrCurrent(vals, cur.Data, "cf_zone_id"),
			CDNCFZoneMap:    pickOrCurrent(vals, cur.Data, "cf_zone_map"),
			CDNCFScheme:     pickOrCurrent(vals, cur.Data, "cf_scheme"),
			CDNCFDebounce:   pickOrCurrent(vals, cur.Data, "cf_debounce"),
			CDNCFAPIToken:   vals["cf_api_token"],
			CDNCFClearToken: vals["cf_clear_token"],
		}

		editable = cdnEditableKeys
		vals, err = buildCDNValues(svc, tmp, cur.Data)
	}
	if err != nil {
		return nil, err
	}
	return mergeGroup(cur.Data, editable, vals), nil
}

func pickOrCurrent(overrides map[string]string, cur map[string]any, key string) string {
	if v, ok := overrides[key]; ok {
		return v
	}
	s, _ := cur[key].(string)
	return strings.TrimSpace(s)
}

// PrepareSystemSettings 校验一次提交的所有分组，按固定顺序生成同一事务的写入内容。
func PrepareSystemSettings(ctx context.Context, svc sysconfigcontract.ConfigReader, dict SettingsDictionary, language string, req *sysconfigdto.SystemSaveReq) ([]sysconfigdto.SetGroupReq, error) {
	vals := map[string]string{
		"default_lang":       strings.TrimSpace(req.DefaultLang),
		"site_lang_url_mode": strings.TrimSpace(req.SiteLangURLMode),
		"default_country":    strings.TrimSpace(req.DefaultCountry),
		"default_currency":   strings.TrimSpace(req.DefaultCurrency),
	}
	if !slices.Contains(siteLangURLModeValues, vals["site_lang_url_mode"]) {
		return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
	}
	if err := validateOptions(ctx, dict, language, vals); err != nil {
		return nil, err
	}
	groups := make([]sysconfigdto.SetGroupReq, 0, 4)
	for _, g := range []struct {
		key     string
		version int64
		keys    []string
	}{
		{sysconfigcontract.GroupI18n, req.I18NVersion, i18nEditableKeys},
		{sysconfigcontract.GroupTrade, req.TradeVersion, tradeEditableKeys},
		{sysconfigcontract.GroupAppearance, req.AppearanceVersion, appearanceEditableKeys},
		{sysconfigcontract.GroupCDN, req.CDNVersion, cdnEditableKeys},
	} {
		if g.key == sysconfigcontract.GroupAppearance && !hasAppearanceInput(req) || g.key == sysconfigcontract.GroupCDN && !hasCDNInput(req) {
			continue
		}
		cur, err := svc.GetGroup(ctx, g.key)
		if err != nil {
			if g.key == sysconfigcontract.GroupCDN && g.version <= 0 {
				return nil, sysconfigenums.Err(sysconfigenums.ErrVersionRequired)
			}
			if errors.Is(err, sysconfigcontract.ErrGroupNotFound) {
				err = sysconfigenums.Err(sysconfigenums.AdminSystemGroupMissing)
			}
			return nil, facing.WithStatus(err, http.StatusInternalServerError)
		}
		fields := vals
		switch g.key {
		case sysconfigcontract.GroupAppearance:
			fields, err = validateAppearanceInput(req)
			if err != nil {
				return nil, err
			}
			if stringMapMatchesCurrent(cur.Data, g.keys, fields) {
				continue
			}
		case sysconfigcontract.GroupCDN:
			fields, err = buildCDNValues(svc, req, cur.Data)
			if err != nil {
				return nil, err
			}
			// 未修改且未显式提交或清空令牌时，跳过 CDN 写入，防止误升版覆盖文件配置。
			if strings.TrimSpace(req.CDNCFAPIToken) == "" && !isFormChecked(req.CDNCFClearToken) && cdnValuesMatchCurrent(cur.Data, fields) {
				continue
			}
		}
		if g.version <= 0 {
			return nil, sysconfigenums.Err(sysconfigenums.ErrVersionRequired)
		}
		groups = append(groups, sysconfigdto.SetGroupReq{GroupKey: g.key, Version: g.version, Data: mergeGroup(cur.Data, g.keys, fields)})
	}
	return groups, nil
}

func validateOptions(ctx context.Context, dict SettingsDictionary, language string, vals map[string]string) error {
	for _, k := range []string{"default_lang", "default_country", "default_currency"} {
		if v, ok := vals[k]; ok && v == "" {
			return sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
		}
	}
	if lang, ok := vals["default_lang"]; ok {
		langs, err := dict.ListDictOptions(ctx, "language")
		if err != nil {
			return facing.WithStatus(err, http.StatusInternalServerError)
		}
		if !hasCode(langs, lang) {
			return sysconfigenums.Err(sysconfigenums.AdminSystemErrLangUnknown)
		}
	}
	if currency, ok := vals["default_currency"]; ok {
		currencies, err := dict.ListDictOptions(ctx, "currency")
		if err != nil {
			return facing.WithStatus(err, http.StatusInternalServerError)
		}
		if !hasCode(currencies, currency) {
			return sysconfigenums.Err(sysconfigenums.AdminSystemErrCurrencyUnknown)
		}
	}
	if country, ok := vals["default_country"]; ok {
		countries, err := dict.ListCountryOptions(ctx, language)
		if err != nil {
			return facing.WithStatus(err, http.StatusInternalServerError)
		}
		if !hasCountryCode(countries, country) {
			return sysconfigenums.Err(sysconfigenums.AdminSystemErrCountryUnknown)
		}
	}
	return nil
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
	if !slices.Contains(appearanceModeValues, mode) ||
		!slices.Contains(appearancePaletteValues, pal) ||
		!slices.Contains(appearancePresetValues, preset) ||
		!slices.Contains(appearanceStyleValues, style) ||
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

func hasCode(opts []sysconfigdto.DictOption, code string) bool {
	for _, o := range opts {
		if o.Code == code {
			return true
		}
	}
	return false
}

func hasCountryCode(opts []sysconfigdto.CountryOption, code string) bool {
	for _, o := range opts {
		if o.Code == code {
			return true
		}
	}
	return false
}
func hasCDNInput(req *sysconfigdto.SystemSaveReq) bool {
	if req == nil {
		return false
	}
	return req.CDNVersion > 0 ||
		strings.TrimSpace(req.CDNEdgeMaxAge) != "" ||
		strings.TrimSpace(req.CDNCFEnabled) != "" ||
		strings.TrimSpace(req.CDNCFAPIToken) != "" ||
		strings.TrimSpace(req.CDNCFClearToken) != "" ||
		strings.TrimSpace(req.CDNCFZoneID) != "" ||
		strings.TrimSpace(req.CDNCFZoneMap) != "" ||
		strings.TrimSpace(req.CDNCFScheme) != "" ||
		strings.TrimSpace(req.CDNCFDebounce) != ""
}

func cdnValuesMatchCurrent(cur map[string]any, next map[string]string) bool {
	curEdge, _ := cur["edge_max_age"].(string)
	if strings.TrimSpace(curEdge) == "" {
		curEdge = "0"
	}
	curEnabled, _ := cur["cf_enabled"].(string)
	if strings.TrimSpace(curEnabled) == "" {
		curEnabled = "false"
	}
	curEnabled = strconv.FormatBool(strings.EqualFold(strings.TrimSpace(curEnabled), "true"))
	curZoneID, _ := cur["cf_zone_id"].(string)
	curZoneMap, _ := cur["cf_zone_map"].(string)
	curScheme, _ := cur["cf_scheme"].(string)
	curDebounce, _ := cur["cf_debounce"].(string)
	if strings.TrimSpace(curDebounce) == "" {
		curDebounce = "1s"
	}
	return strings.TrimSpace(curEdge) == next["edge_max_age"] &&
		curEnabled == next["cf_enabled"] &&
		strings.TrimSpace(curZoneID) == next["cf_zone_id"] &&
		strings.TrimSpace(curZoneMap) == next["cf_zone_map"] &&
		strings.ToLower(strings.TrimSpace(curScheme)) == next["cf_scheme"] &&
		strings.TrimSpace(curDebounce) == next["cf_debounce"]
}

func buildCDNValues(svc sysconfigcontract.ConfigReader, req *sysconfigdto.SystemSaveReq, current map[string]any) (map[string]string, error) {
	edgeAge := 0
	if raw := strings.TrimSpace(req.CDNEdgeMaxAge); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > MaxCDNEdgeMaxAgeSec {
			return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
		}
		edgeAge = n
	}
	scheme := strings.ToLower(strings.TrimSpace(req.CDNCFScheme))
	if scheme != "" && scheme != "http" && scheme != "https" {
		return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
	}
	deb := strings.TrimSpace(req.CDNCFDebounce)
	if deb == "" {
		deb = "1s"
	}
	if d, err := time.ParseDuration(deb); err != nil || d <= 0 {
		return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
	}
	zm, normMap, zerr := ParseCDNZoneMap(req.CDNCFZoneMap)
	if zerr != nil {
		return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
	}
	enabled := isFormChecked(req.CDNCFEnabled)
	zoneID := strings.TrimSpace(req.CDNCFZoneID)
	tokEnc, terr := resolveCDNTokenEnc(svc, req, current)
	if terr != nil {
		return nil, terr
	}
	if enabled && zoneID == "" && len(zm) == 0 {
		return nil, sysconfigenums.Err(sysconfigenums.ErrInvalidParam)
	}
	return map[string]string{
		"edge_max_age":     strconv.Itoa(edgeAge),
		"cf_enabled":       strconv.FormatBool(enabled),
		"cf_api_token_enc": tokEnc,
		"cf_zone_id":       zoneID,
		"cf_zone_map":      normMap,
		"cf_scheme":        scheme,
		"cf_debounce":      deb,
	}, nil
}

func resolveCDNTokenEnc(svc sysconfigcontract.ConfigReader, req *sysconfigdto.SystemSaveReq, current map[string]any) (string, error) {
	if isFormChecked(req.CDNCFClearToken) {
		return "", nil
	}
	if plain := strings.TrimSpace(req.CDNCFAPIToken); plain != "" {
		mgr, ok := svc.(interface{ EncryptCDNToken(string) (string, error) })
		if !ok {
			return "", facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrInvalidParam), http.StatusInternalServerError)
		}
		enc, err := mgr.EncryptCDNToken(plain)
		if err != nil {
			return "", facing.WithStatus(err, http.StatusInternalServerError)
		}
		return enc, nil
	}
	prev, _ := current["cf_api_token_enc"].(string)
	return strings.TrimSpace(prev), nil
}

func isFormChecked(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}
