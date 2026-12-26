package sysconfigcontract

import (
	"context"
	"errors"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
)

type Service interface {
	GetGroup(ctx context.Context, groupKey string) (*Group, error)

	ListGroups(ctx context.Context) ([]Group, error)

	SetGroup(ctx context.Context, req *SetGroupReq) (*Group, error)

	SetGroups(ctx context.Context, req *SetGroupsReq) ([]Group, error)
}

type DictOptionsReader interface {
	ListDictOptions(ctx context.Context, dictType string) ([]DictOption, error)
}

type DictReader interface {
	DictOptionsReader

	ListCountryOptions(ctx context.Context, lang string) ([]CountryOption, error)

	CountryLabel(ctx context.Context, lang, code string) string
}

var ErrGroupNotFound = errors.New("sysconfig: 配置分组不存在")

type ConfigReader interface {
	GetGroup(ctx context.Context, groupKey string) (*Group, error)
}

type Group = sysconfigdto.Group

type SetGroupReq = sysconfigdto.SetGroupReq

type DictOption = sysconfigdto.DictOption

type CountryOption = sysconfigdto.CountryOption

type SetGroupsReq = sysconfigdto.SetGroupsReq

const (
	GroupI18n = "i18n"

	GroupTrade = "trade"

	GroupAI = "ai"

	GroupAppearance = "appearance"

	GroupCDN = "cdn"
)

const (
	KeyDefaultLang = "default_lang"

	KeySiteLangURLMode = "site_lang_url_mode"

	KeyLangURLCodes = "lang_url_codes"

	KeyThemeMode     = "theme_mode"
	KeyThemePalette  = "theme_palette"
	KeyCustomPrimary = "custom_primary"
	KeyLoginPreset   = "login_preset"
	KeyLoginStyle    = "login_style"
	KeyBrandDomain   = "brand_domain"

	KeyCDNEdgeMaxAge    = "edge_max_age"
	KeyCDNCFEnabled     = "cf_enabled"
	KeyCDNCFAPITokenEnc = "cf_api_token_enc"
	KeyCDNCFZoneID      = "cf_zone_id"
	KeyCDNCFZoneMap     = "cf_zone_map"
	KeyCDNCFScheme      = "cf_scheme"
	KeyCDNCFDebounce    = "cf_debounce"

	KeyAIDefaultHomeTab         = "default_home_tab"
	KeyAISEODefaultMode         = "seo_default_mode"
	KeyAISEOExternalPaidEnabled = "seo_external_paid_enabled"
	KeyAIMaxAutoRevisions       = "max_auto_revisions"
)

// AIWorkbenchDefaults 是系统级 AI 工作台与 SEO 默认策略（任务书第 1 节建议默认值）。
type AIWorkbenchDefaults struct {
	DefaultHomeTab         string
	SEODefaultMode         string
	SEOExternalPaidEnabled bool
	MaxAutoRevisions       int
}

// AIWorkbenchDefaultsReader 是首页/工作台/SEO 消费的只读系统默认值接口。
type AIWorkbenchDefaultsReader interface {
	AIWorkbenchDefaults(ctx context.Context) (AIWorkbenchDefaults, error)
}
