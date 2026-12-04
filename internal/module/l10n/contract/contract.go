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
type EntityLister interface {
	ListL10nEntities(ctx context.Context, projectID string, q EntityQuery) (pagination.Result[EntitySummary], error)
}

// RouteReader 由业务模块在构建/发布前读取实体的多语种规范路径。
//
// 它只读已审 slug（草稿永不参与），并把站点语言 URL 方案应用到路径上：
// 构建期用它冻结 RouteMapSnapshot，激活期只读冻结结果。
type RouteReader interface {
	RoutesFor(ctx context.Context, projectID string, ref l10n.EntityRef, defaultPath string, langs []string) ([]publish.RouteEntry, error)
}

// EditorSlot 是编辑期一个槽位的完整事实：主语言原文、已生效译文、草稿与版本。
// 与翻译中心的 SlotView 同源，供就地编辑（工作台检查器、CMS 编辑页）读取。
type EditorSlot struct {
	Path           string
	Kind           string
	Source         string
	Approved       string
	ApprovedSource string
	Draft          string
	DraftEngine    string
	Version        int64
	Missing        bool
	Stale          bool
	Synced         bool
	DraftStale     bool
	// Suggestions 是翻译记忆里与当前主语言原文同语的已生效译文（最多一条），
	// 供编辑页「套用记忆」按钮与提示使用。
	Suggestions []MemorySuggestion
}

// MemorySuggestion 是翻译记忆的一条建议：同源文的已审译文。
type MemorySuggestion struct {
	SourceText string
	Text       string
}

// SlotReader 由 l10n 模块实现：读某实体在某语种下的全部槽位事实（含归属校验）。
type SlotReader interface {
	EditorSlots(ctx context.Context, projectID, entityType, entityID, lang string) ([]EditorSlot, error)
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
	Rows      []EditorSlot
}

// EditReader 由 l10n 模块实现：一次给出编辑页所需的语种清单与槽位事实。
type EditReader interface {
	EditFacts(ctx context.Context, projectID, entityType, entityID, lang string) (EditFacts, error)
}
