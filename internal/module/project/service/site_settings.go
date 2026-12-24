package projectservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/web/pathkit"
)

type siteSettingsWriter interface {
	Detail(context.Context, *projectdto.DetailReq) (*projectdto.ProjectResp, error)
	Update(context.Context, *projectdto.UpdateReq) (*projectdto.ProjectResp, error)
}

// SaveSiteSettings 校验并合并主表单，仅在写入成功后报告构建相关配置是否变化。
func SaveSiteSettings(ctx context.Context, projects siteSettingsWriter, form *projectdto.SiteSettingsForm) (bool, error) {
	projectID := form.ProjectID
	name := strings.TrimSpace(form.Name)

	if projectID == "" {
		return false, projectenums.Err(projectenums.ErrProjectRequired)
	}
	if name == "" {
		return false, projectenums.Err(projectenums.ErrSiteSettingsNameRequired)
	}

	project, err := projects.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err == nil && project == nil {
		err = ErrProjectNotFound
	}
	if err != nil {
		if _, marked := facing.StatusOf(err); !marked && errors.Is(err, ErrProjectNotFound) {
			return false, facing.WithStatus(err, http.StatusNotFound)
		}
		return false, err
	}

	patterns, patErr := siteURLPatterns(form.URLPatterns())
	if patErr != nil {
		logger.Scene("site_settings").With("project", projectID).Error(patErr, "URL 路径模式校验失败")
		return false, projectenums.Err(urlPatternErrKey(patErr))
	}
	ga4ID, ok := builder.NormalizeGA4MeasurementID(form.GA4MeasurementID)
	if !ok && ga4ID != "" {
		return false, projectenums.Err(projectenums.ErrGA4IDInvalid)
	}
	searchConsoleToken, ok := builder.NormalizeSearchConsoleVerification(form.SearchConsoleVerification)
	if !ok && searchConsoleToken != "" {
		return false, projectenums.Err(projectenums.ErrGSCVerificationInvalid)
	}

	baseCents, baseErr := projectdto.ParseYuanToCents(form.ShippingBaseFee)
	if baseErr != nil {
		return false, projectenums.Err(projectenums.ErrShippingBaseFeeInvalid)
	}
	thresholdCents, thresholdErr := projectdto.ParseYuanToCents(form.ShippingFreeThreshold)
	if thresholdErr != nil {
		return false, projectenums.Err(projectenums.ErrShippingFreeThresholdInvalid)
	}

	if _, nerr := projectdto.NormalizeShippingPolicy(baseCents, thresholdCents); nerr != nil {
		return false, projectenums.Err(projectenums.ErrShippingFreeThresholdInvalid)
	}

	notFoundHTML := strings.TrimSpace(form.NotFoundHTML)
	if len(notFoundHTML) > maxNotFoundHTMLLen {
		return false, projectenums.Err(projectenums.ErrNotFoundHTMLTooLong)
	}
	settingsJSON, err := mergeSiteSettings(project.Settings, projectcontract.SiteSettings{
		SiteName:         strings.TrimSpace(form.SiteName),
		SiteDesc:         strings.TrimSpace(form.SiteDesc),
		Domain:           strings.TrimSpace(form.Domain),
		ContactEmail:     strings.TrimSpace(form.ContactEmail),
		GA4MeasurementID: ga4ID,

		SearchConsoleVerification: searchConsoleToken,
		IndexNowKey:               strings.TrimSpace(form.IndexNowKey),

		NotFoundHTML: notFoundHTML,
		SitemapMode:  sitemapModeOfForm(form.SitemapMode),
		URLPatterns:  patterns,

		ShippingBaseFee:       baseCents,
		ShippingFreeThreshold: thresholdCents,
	})
	if err != nil {
		return false, err
	}

	settingsChanged := siteSettingsDiffer(project.Settings, settingsJSON)
	// 不把受独立入口/行锁保护的键从旧快照回写给 Update，由 Update 在行锁内保留最新值。
	updateSettings, err := stripProjectOwnedSettings(settingsJSON)
	if err != nil {
		return false, err
	}
	if _, err := projects.Update(ctx, &projectcontract.UpdateReq{
		ID: projectID, Name: name, Settings: updateSettings,
	}); err != nil {
		return false, err
	}

	return settingsChanged, nil
}

var errURLPatternConflict = errors.New("url pattern conflict")

// siteURLPatterns 校验并归一站点设置表单里的 URL 规则（urlPattern_<kind>），并检测跨种类冲突。
func siteURLPatterns(values map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(values))
	for _, kind := range projectcontract.KnownURLKinds {
		raw := strings.TrimSpace(values[kind])
		if raw == "" {
			continue
		}
		if perr := pathkit.ValidatePattern(raw); perr != nil {
			return nil, perr
		}
		out[kind] = pathkit.NormalizeSitePath(raw)
	}
	seen := make(map[string]string, len(projectcontract.KnownURLKinds))
	for _, kind := range projectcontract.KnownURLKinds {
		eff := pathkit.NormalizeSitePath(projectcontract.URLPatternOf(kind, out))
		if prev, ok := seen[eff]; ok {
			return nil, fmt.Errorf("%w: %s vs %s (%s)", errURLPatternConflict, prev, kind, eff)
		}
		seen[eff] = kind
	}
	return out, nil
}

// urlPatternErrKey 把路径模式的哨兵错误映射成业务错误键（界面文案归词条）。
func urlPatternErrKey(err error) string {
	switch {
	case errors.Is(err, errURLPatternConflict):
		return projectenums.ErrURLPatDup
	case errors.Is(err, pathkit.ErrPatternEmpty):
		return projectenums.ErrURLPatEmpty
	case errors.Is(err, pathkit.ErrPatternTooLong):
		return projectenums.ErrURLPatLong
	case errors.Is(err, pathkit.ErrPatternNotAbsolute):
		return projectenums.ErrURLPatAbs
	case errors.Is(err, pathkit.ErrPatternHasQuery):
		return projectenums.ErrURLPatQuery
	case errors.Is(err, pathkit.ErrPatternBadChar):
		return projectenums.ErrURLPatChar
	case errors.Is(err, pathkit.ErrPatternNoPlaceholder):
		return projectenums.ErrURLPatPlace
	default:
		return projectenums.ErrBadURLPattern
	}
}

func siteSettingsDiffer(before, after json.RawMessage) bool {
	var b, a map[string]any
	if err := json.Unmarshal(before, &b); err != nil {
		return true
	}
	if err := json.Unmarshal(after, &a); err != nil {
		return true
	}
	return !reflect.DeepEqual(b, a)
}

// stripProjectOwnedSettings 剔除由独立入口维护的键（modules / 脚本 / langURLMode），
// 防止 SaveSiteSettings 携带旧快照覆盖并发修改，由 Service.Update 在行锁内保留最新值。
func stripProjectOwnedSettings(raw json.RawMessage) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
	}
	for _, key := range []string{"modules", "headScripts", "bodyScripts", "langURLMode"} {
		delete(obj, key)
	}
	return json.Marshal(obj)
}

const maxNotFoundHTMLLen = 32 * 1024

func sitemapModeOfForm(raw string) string {
	if strings.TrimSpace(raw) == "split" {
		return "split"
	}
	return ""
}

func mergeSiteSettings(raw json.RawMessage, fields projectcontract.SiteSettings) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
	}
	if obj == nil {
		return nil, ErrInvalidSettings
	}
	setMap := func(key string, value map[string]string) error {
		if len(value) == 0 {
			delete(obj, key)
			return nil
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		obj[key] = encoded
		return nil
	}
	setString := func(key, value string) error {
		if value == "" {
			delete(obj, key)
			return nil
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		obj[key] = encoded
		return nil
	}

	setInt64 := func(key string, value int64) error {
		if value == 0 {
			delete(obj, key)
			return nil
		}
		obj[key] = json.RawMessage(strconv.FormatInt(value, 10))
		return nil
	}

	if err := setInt64("shippingBaseFee", fields.ShippingBaseFee); err != nil {
		return nil, err
	}
	if err := setInt64("shippingFreeThreshold", fields.ShippingFreeThreshold); err != nil {
		return nil, err
	}
	if err := setString("siteName", fields.SiteName); err != nil {
		return nil, err
	}
	if err := setString("siteDesc", fields.SiteDesc); err != nil {
		return nil, err
	}
	if err := setString("domain", fields.Domain); err != nil {
		return nil, err
	}
	if err := setMap("urlPatterns", fields.URLPatterns); err != nil {
		return nil, err
	}
	if err := setString("contactEmail", fields.ContactEmail); err != nil {
		return nil, err
	}
	if err := setString("ga4MeasurementId", fields.GA4MeasurementID); err != nil {
		return nil, err
	}
	if err := setString("searchConsoleVerification", fields.SearchConsoleVerification); err != nil {
		return nil, err
	}
	if err := setString("indexNowKey", fields.IndexNowKey); err != nil {
		return nil, err
	}

	if err := setString("notFoundHtml", fields.NotFoundHTML); err != nil {
		return nil, err
	}
	if err := setString("sitemapMode", fields.SitemapMode); err != nil {
		return nil, err
	}
	return json.Marshal(obj)
}
