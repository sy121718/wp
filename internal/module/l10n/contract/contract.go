package l10ncontract

import (
	"context"
	"time"

	l10ndto "go_wp/internal/module/l10n/dto"
	"go_wp/pkg/l10n"
	"go_wp/pkg/pagination"
	"go_wp/pkg/publish"
)

// SnapshotReader 由业务模块在构建/发布前读取冻结译文。
// 实现只返回 approved 值，草稿永不进入快照。
type SnapshotReader interface {
	SnapshotFor(ctx context.Context, projectID string, refs []l10n.EntityRef, langs []string) (*publish.L10nSnapshot, error)
}

// ProjectOption 是翻译中心工程筛选下拉的一行事实：直透 dto，不另造同形结构。
// 组合根只经本契约传工程，不直接依赖模块 dto。
type ProjectOption = l10ndto.ProjectOption

// EntitySummary 是翻译中心列表里的一行实体事实：只带展示与跳转所需的最小字段。
type EntitySummary struct {
	ID        string
	Title     string
	Path      string
	UpdatedAt time.Time
}

// EntityQuery 是实体目录的分页与关键字查询（关键字语义由各模块自己解释）。
type EntityQuery struct {
	Page    int
	Limit   int
	Keyword string
}

// PreTranslateEnqueuer 是本地化服务对业务模块暴露的自动预译入口。
//
// 主语言内容保存/发布后由业务模块调用；是否真的派发取决于工程开关，
// 且实现内部异步执行，不阻塞保存与发布请求。
type PreTranslateEnqueuer interface {
	EnqueueAuto(ctx context.Context, projectID, entityType, entityID string)
}

// EntityLister 由业务模块实现：只读列举本模块可翻译的实体。
//
// 翻译中心需要「完全没有译文」的实体也能出现在列表里，所以目录不能从
// sys_localization 反查，必须由拥有实体的模块给事实。
type EntityLister func(ctx context.Context, projectID, keyword string, resolve pagination.Range) ([]EntitySummary, int64, error)

// RouteReader 由业务模块在构建/发布前读取实体的多语种规范路径。
//
// 它只读已审 slug（草稿永不参与），并把站点语言 URL 方案应用到路径上：
// 构建期用它冻结 RouteMapSnapshot，激活期只读冻结结果。
type RouteReader interface {
	RoutesFor(ctx context.Context, projectID string, ref l10n.EntityRef, defaultPath string, langs []string) ([]publish.RouteEntry, error)
}

type EditorSlots = l10ndto.EditorSlots
type EditorSlot = l10ndto.EditorRow
type MemorySuggestion = l10ndto.Suggestion

// SlotReader 由 l10n 模块实现：读某实体在某语种下的全部槽位事实（含归属校验）。
type SlotReader interface {
	EditorSlots(ctx context.Context, projectID, entityType, entityID, lang string) (EditorSlots, error)
}

// EditFacts 是编辑页/工作台共用的本地化编辑事实：语种清单 + 当前语种槽位。
type EditFacts struct {
	ProjectID  string
	EntityType string
	EntityID   string

	Langs       []string
	DefaultLang string
	Lang        string
	// Localized 表示当前语种不是工程主语言：编辑页据此锁定非本地化字段。
	Localized bool
	Slots     EditorSlots
}

// EditReader 由 l10n 模块实现：一次给出编辑页所需的语种清单与槽位事实。
type EditReader interface {
	EditFacts(ctx context.Context, projectID, entityType, entityID, lang string) (EditFacts, error)
}

type ExpertOption = l10ndto.ExpertOption

// MarketExperts 在翻译原文的工程内检查当前账号。仅单次试写需要读取已隔离的角色偏好。
type MarketExperts interface {
	TranslationExperts(ctx context.Context, projectID, siteID, lang string) ([]ExpertOption, error)
	TranslationExpert(ctx context.Context, projectID, siteID, lang, ref string) (ExpertOption, string, error)
}
