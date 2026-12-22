package projectcontract

import (
	"context"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"

	"gorm.io/gorm"
)

type (
	CreateReq           = projectdto.CreateReq
	UpdateReq           = projectdto.UpdateReq
	DetailReq           = projectdto.DetailReq
	ProjectResp         = projectdto.ProjectResp
	RetentionPolicyResp = projectdto.RetentionPolicyResp
	ThemeCreateReq      = projectdto.ThemeCreateReq
	ThemeUpdateReq      = projectdto.ThemeUpdateReq
	ThemeResp           = projectdto.ThemeResp
	LocaleItem          = projectdto.LocaleItem
	LocalesSaveReq      = projectdto.LocalesSaveReq
	LocaleResp          = projectdto.LocaleResp

	SiteSettings = projectdto.SiteSettings
)

type RetentionPolicyReader interface {
	ListRetentionPolicies(ctx context.Context) (res []projectdto.RetentionPolicyResp, err error)
}

// ProjectResolver 解析显式传入或单工程默认工程 ID。
type ProjectResolver interface {
	ResolveProjectID(ctx context.Context, explicit string) (string, error)
}

// Resolve 通过 ProjectResolver 解析显式或默认工程 ID；resolver 缺失时返回 missingErr。
func Resolve(ctx context.Context, r ProjectResolver, explicit string, missingErr error) (string, error) {
	if r == nil {
		return "", missingErr
	}
	return r.ResolveProjectID(ctx, explicit)
}

// ProjectLister 供后台页面工程选择器使用的窄接口。
type ProjectLister interface {
	List(ctx context.Context) (res []projectdto.ProjectResp, err error)
}

// ProjectIDs 供后台任务与聚合查询使用的工程 ID 列表窄接口。
type ProjectIDs interface {
	ListProjectIDs(ctx context.Context) ([]string, error)
}

// ProjectReader 是全仓共享的只读工程读口（不暴露任何写方法）。
type ProjectReader interface {
	ProjectLister
	ProjectIDs
	ProjectResolver
	Exists(ctx context.Context, id string) (exists bool, err error)
	Detail(ctx context.Context, req *projectdto.DetailReq) (res *projectdto.ProjectResp, err error)
	DefaultLocale(ctx context.Context, projectID string) (string, error)
	EnabledLangs(ctx context.Context, projectID string) (langs []string, err error)
	SiteLangURLMode(ctx context.Context, projectID string) (raw string, err error)
	GetTheme(ctx context.Context, id string) (res *projectdto.ThemeResp, err error)
	ListThemesByBlockID(ctx context.Context, blockID string) (res []projectdto.ThemeResp, err error)
}

// ProjectCreator 仅用于需要快速建站的页面入口（写口不进共享读口）。
type ProjectCreator interface {
	Create(ctx context.Context, req *projectdto.CreateReq) (res *projectdto.ProjectResp, err error)
}

// ModuleSettingsPort 是工程级模块设置读写端口（底层存于 projects.settings.modules.<namespace>）。
type ModuleSettingsPort interface {
	GetModuleSettings(ctx context.Context, projectID, namespace string) (json.RawMessage, error)
	SaveModuleSettings(ctx context.Context, projectID, namespace string, data json.RawMessage) error
}

// PickSelected 从工程列表中选出当前生效的工程 ID：
// raw 非空（去空白后）返回 trimmed raw；否则若列表非空返回首个工程 ID；否则返回空串。
func PickSelected(raw string, projects []ProjectResp) string {
	if id := strings.TrimSpace(raw); id != "" {
		return id
	}
	if len(projects) > 0 {
		return projects[0].ID
	}
	return ""
}

var ParseSiteSettings = projectdto.ParseSiteSettings

type ProjectService interface {
	Create(ctx context.Context, req *projectdto.CreateReq) (res *projectdto.ProjectResp, err error)

	List(ctx context.Context) (res []projectdto.ProjectResp, err error)
	ListProjectIDs(ctx context.Context) ([]string, error)
	Detail(ctx context.Context, req *projectdto.DetailReq) (res *projectdto.ProjectResp, err error)
	Update(ctx context.Context, req *projectdto.UpdateReq) (res *projectdto.ProjectResp, err error)
	Exists(ctx context.Context, id string) (exists bool, err error)
	ResolveProjectID(ctx context.Context, explicit string) (string, error)

	ListThemes(ctx context.Context, projectID string) (res []projectdto.ThemeResp, err error)

	ListThemesByBlockID(ctx context.Context, blockID string) (res []projectdto.ThemeResp, err error)

	GetTheme(ctx context.Context, id string) (res *projectdto.ThemeResp, err error)

	CreateTheme(ctx context.Context, req *projectdto.ThemeCreateReq) (res *projectdto.ThemeResp, err error)

	UpdateTheme(ctx context.Context, req *projectdto.ThemeUpdateReq) (res *projectdto.ThemeResp, err error)

	ApplyThemePreset(ctx context.Context, themeID, presetKey string) (res *projectdto.ThemeResp, err error)
	ExportTheme(ctx context.Context, id string) (name string, settings json.RawMessage, err error)
	ImportTheme(ctx context.Context, id string, raw json.RawMessage) (*projectdto.ThemeResp, error)
	CopyTheme(ctx context.Context, req *projectdto.ThemeCopyReq) (*projectdto.ThemeResp, error)
	ListThemeCopySources(ctx context.Context, targetProjectID string) ([]projectdto.ThemeCopySourceResp, error)

	DeleteTheme(ctx context.Context, id string) (err error)

	EnsureDefaultThemes(ctx context.Context) (fixed int, err error)

	ListLocales(ctx context.Context, projectID string) (res []projectdto.LocaleResp, err error)

	EnabledLangs(ctx context.Context, projectID string) (langs []string, err error)

	DefaultLocale(ctx context.Context, projectID string) (lang string, err error)

	SiteLangURLMode(ctx context.Context, projectID string) (raw string, err error)

	LocaleRetireImpacts(ctx context.Context, projectID string, langs []string) (affectedByLang map[string]int, err error)

	SaveLocales(ctx context.Context, req *projectdto.LocalesSaveReq) (res []projectdto.LocaleResp, err error)

	StructureTemplateOptions(ctx context.Context, projectID string) (opts []StructureTemplateOption, err error)
}

type StructureTemplateOption struct {
	ID   string
	Name string

	EntityType string

	IsDefault bool
}

type StructureTemplateOptionsPort interface {
	ListStructureTemplateOptions(ctx context.Context, projectID string) (opts []StructureTemplateOption, err error)
}

type LocaleRetirePort interface {
	LocaleRetireImpact(ctx context.Context, projectID, lang string) (affected int, err error)

	RetireLocale(ctx context.Context, projectID, lang string) (retired int, err error)

	// LocaleRetireImpacts 一次批量评估多语种退役将影响的激活路径数。
	LocaleRetireImpacts(ctx context.Context, projectID string, langs []string) (affectedByLang map[string]int, err error)

	// RetireLocales 一次批量执行多语种路由与发布产物退役。
	RetireLocales(ctx context.Context, projectID string, langs []string) (retired int, err error)
}

// LocaleRetireIntentPort 是可选的同事务持久待办接口：
// 在站点语言清单提交的同一事务内先持久化 retire_locales 待办回执，
// 提交后再执行真实下线；若下线事务写回执前失败，重启/收敛仍可凭该回执完成收尾。
type LocaleRetireIntentPort interface {
	RegisterLocaleRetireTx(ctx context.Context, tx *gorm.DB, projectID string, langs []string) (receiptID string, err error)
	ExecuteLocaleRetireIntent(ctx context.Context, projectID, receiptID string, langs []string) (retired int, err error)
}
