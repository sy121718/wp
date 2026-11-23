package blockdto

import (
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

type CloneResp struct {
	Document json.RawMessage `json:"document"`
}

type BlockResp struct {
	ID        string          `json:"id"`
	ProjectID string          `json:"projectId"`
	Name      string          `json:"name"`
	Kind      string          `json:"kind"`
	Category  string          `json:"category"`
	ReuseMode string          `json:"reuseMode"`
	Document  json.RawMessage `json:"document"`
	CreatedAt utils.JSONTime  `json:"createdAt"`
	UpdatedAt utils.JSONTime  `json:"updatedAt"`

	Version int64 `json:"version"`

	PresetKey     *string `json:"presetKey,omitempty"`
	PresetVersion *int    `json:"presetVersion,omitempty"`
}

// BlockRow 是区块管理列表里的一行。
type BlockRow struct {
	ID        string
	ProjectID string
	Name      string
	Kind      string
	ReuseMode string
	UpdatedAt utils.JSONTime

	RefCount int64
}

// BlockNewPageData 是新建块整页的渲染数据。
type BlockNewPageData struct {
	Title    string `view:"title"`
	Projects []projectcontract.ProjectResp

	SelectedProject string
}

// BlockEditPageData 是编辑块整页的渲染数据。
type BlockEditPageData struct {
	Title string `view:"title"`

	ID        string
	ProjectID string
	Name      string
	Kind      string
	Category  string
	ReuseMode string
	Version   int64
}

// BlocksPageData 是区块管理整页数据。
type BlocksPageData struct {
	Title    string
	Projects []projectcontract.ProjectResp

	SelectedProject string
	Headers         []BlockRow
	Footers         []BlockRow
	Blocks          []BlockRow

	StaleImpact StaleImpactView
}

// StalePageRow 是待重建页面影响面里的一行。
type StalePageRow struct {
	ID          string
	Path        string
	ProjectID   string
	ProjectName string
}

// StaleImpactView 是区块管理页的待重建影响面。
type StaleImpactView struct {
	Available bool
	Pages     []StalePageRow
	Total     int
	Truncated bool
	Limit     int

	Hint string
}

// StaleDrawerRow 是待重建页面抽屉里的一行。
type StaleDrawerRow struct {
	ID             string
	Path           string
	ProjectName    string
	Published      bool
	RebuildFailure RebuildFailureView
}

// StalePagesDrawerView 是待重建页面抽屉片段的数据。
type StalePagesDrawerView struct {
	Rows         []StaleDrawerRow
	Total        int
	Truncated    bool
	Limit        int
	MultiProject bool
}

// RebuildFailureView 是页面最近一次重建失败的事实。
type RebuildFailureView struct {
	StageKey      string
	StageFallback string

	At string

	Has bool
}
