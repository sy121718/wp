package l10ndto

import (
	"time"

	"go_wp/pkg/pagination"
)

// SlotView 是槽位卡片的渲染事实（模板只做显示）。
type SlotCard struct {
	EntityType     string
	EntityID       string
	Title          string
	SlotPath       string
	Lang           string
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
	Suggestions    []Suggestion
}

// Suggestion 是翻译记忆建议的一行事实。
type Suggestion struct {
	SourceText string
	Text       string
	ApprovedAt time.Time
}

// ProjectOption 是工程下拉的一项。
type ProjectOption struct {
	ID   string
	Name string
}

// EntityRowView 是列表页一行：实体事实 + 完成度计数。
type EntityRowView struct {
	ID         string
	Title      string
	Path       string
	Slots      int
	Missing    int
	Stale      int
	Synced     int
	DraftReady int
	DraftStale int
}

// ListPageView 是翻译中心列表页的渲染事实。
type ListPageView struct {
	ProjectID  string
	EntityType string
	Lang       string
	Keyword    string
	Sync       string
	Syncs      []string
	Draft      string

	Projects   []ProjectOption
	Langs      []string
	Types      []string
	TypeLabels map[string]string

	Rows       []EntityRowView
	Total      int64
	Page       int
	Limit      int
	Pagination pagination.Page
	ReqPath    string

	// AIAvailable 表示组合根装配了槽位翻译器；Setting 是工程级预译设置。
	AIAvailable bool
	Setting     SettingView
}

// SettingView 是工程级 AI 预译设置的渲染事实。
type SettingView struct {
	ProjectID      string
	AutoTranslate  bool
	ProviderKey    string
	Model          string
	MaxConcurrency int
	BatchLimit     int
	Version        int64
}

// OpResult 是 AI 动作与设置保存的统一片段事实。
type OpResult struct {
	Count   int
	Message string
}

// EditorRow 是工作台一行槽位（模板按 Kind 选控件）。
type EditorRow struct {
	Path string
	Kind string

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
	Suggestions    []Suggestion
}

// EditorSlots 汇总同一批槽位及其同步状态。
type EditorSlots struct {
	Rows         []EditorRow
	Synced, Todo int
}

// RoleField 标识可按角色生成候选的已保存字段。
type RoleField struct {
	Path, Source string
}

// EditorFacts 是翻译实体与目标语种下的槽位事实。
type EditorFacts struct {
	// AI 范围只含工程启用的非主语言，计数不含正在运行、排队和受保护的槽位。
	AIReady, AILangEnabled                      bool
	AITargetLangs                               []string
	AIRoles                                     []string
	AIExperts                                   []ExpertOption
	AIRoleFields                                []RoleField
	AIRoleMaxRunes                              int
	AIEligible, AIEligibleAll, AIBatchLimit     int
	ProjectID, EntityType, EntityID, EntityKind string
	Title, Path, DefaultLang, Lang              string
	TargetLangs                                 []string
	Slots                                       EditorSlots
}

// ImportResult 是导入回执：写入的槽位数。
type ImportResult struct {
	Count int
}

// ExpertOption 只公开名称、基础角色与固定版本引用。不得将指令或参考资料送到选择器。
type ExpertOption struct {
	Ref, Name, Base string
}
