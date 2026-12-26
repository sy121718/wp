package navigationdto

type SwapMoveResp struct {
	Moved bool `json:"moved"`

	Reason string `json:"reason,omitempty"`
}

type NavigationResp struct {
	ID        string  `json:"id"`
	ProjectID string  `json:"projectId"`
	SiteID    string  `json:"siteId"`
	Title     string  `json:"title"`
	Path      string  `json:"path"`
	Kind      string  `json:"kind"`
	ParentID  *string `json:"parentId"`
	SortOrder int     `json:"sortOrder"`

	SourceType string `json:"sourceType"`

	SourceID *string `json:"sourceId"`

	Target string `json:"target"`

	PanelBlockID *string `json:"panelBlockId"`

	PanelWidth string `json:"panelWidth"`

	UpdatedAt string `json:"updatedAt"`
}

// NavigationFragmentView 是独立 Jet 导航片段的渲染上下文。
type NavigationFragmentView struct {
	Roots []NavigationFragmentNode
}

// NavigationFragmentNode 只向独立导航片段提供展示用事实。
type NavigationFragmentNode struct {
	Title    string
	Path     string
	Children []NavigationFragmentNode
}

type NavigationNode struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Path       string  `json:"path"`
	SourceType string  `json:"sourceType"`
	SourceID   *string `json:"sourceId"`
	Target     string  `json:"target"`
	SortOrder  int     `json:"sortOrder"`

	PanelBlockID *string `json:"panelBlockId"`
	PanelWidth   string  `json:"panelWidth"`

	UpdatedAt string            `json:"updatedAt"`
	Children  []*NavigationNode `json:"children,omitempty"`
}

// CreatedPanel 记录新建区块及已核验归属的菜单项。
type CreatedPanel struct {
	BlockID   string
	ProjectID string
	Kind      string
	MenuID    string
}
