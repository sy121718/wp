package contentdto

// ArticleCategoryRowResp 是文章分类管理列表行。
type ArticleCategoryRowResp struct {
	ArticleCategoryNode
	ProjectID        string
	ArchivePath      string
	ArticleCount     int
	Published        bool
	HasCustomLanding bool
}

type ArticleCategoryListPageResp struct {
	ProjectID string
	SiteID    string
	Projects  []OptionResp
	Keyword   string
	Rows      []ArticleCategoryRowResp
}

type ArticleCategoryTemplateOption struct{ ID, Name string }

type ArticleCategoryLandingView struct {
	Available         bool
	EntityID          string
	ArchivePath       string
	InstanceID        string
	TemplateID        string
	Templates         []ArticleCategoryTemplateOption
	DefaultTemplateID string
	HasCustomLanding  bool
	Published         bool
	SelectedSiteID    string
	PublicURL         string
}

// ArticleCategoryEditPageResp 是文章分类完整编辑页渲染数据。
type ArticleCategoryEditPageResp struct {
	ProjectID     string
	Form          ArticleCategoryDrawerForm
	Landing       ArticleCategoryLandingView
	ParentOptions []ArticleCategoryParentOption
}

// ArticleCategoryDrawerForm 是文章分类抽屉表单初值。
type ArticleCategoryDrawerForm struct {
	ProjectID        string
	ID               string
	Title            string
	Slug             string
	Description      string
	FeaturedImage    string
	FeaturedImageAlt string
	SortOrder        int
	SEOTitle         string
	SEODescription   string
	ParentID         string
}

// ArticleCategoryDrawerResp 是文章分类新建/编辑抽屉渲染数据。
type ArticleCategoryDrawerResp struct {
	IsNew        bool
	InlineSelect bool
	Form         ArticleCategoryDrawerForm

	// ParentOptions 是「上级分类」下拉的候选：已排除自身与自身后代，选项按层级缩进。
	ParentOptions []ArticleCategoryParentOption
}

// ArticleCategoryParentOption 是上级分类下拉项；Depth 供模板缩进。
type ArticleCategoryParentOption struct {
	ID    string
	Title string
	Depth int
}

// ArticleCategoryNode 是分类树的顺序节点：父在前、子紧随，Depth 供列表缩进。
type ArticleCategoryNode struct {
	Title, ParentTitle, Description string
	ID                              string
	ParentID                        string
	Depth                           int
}

// ArticleCategorySelectResp 是文章表单内就地新建分类后返回的局部下拉框数据。
type ArticleCategorySelectResp struct {
	CategoryOptions []ArticleCategoryOptionResp
	SelectedID      string
	SelectedIDs     []string
}

// ArticleCategoryVisualView 是进入分类可视化落地页工作台的跳转视图。
type ArticleCategoryVisualView struct {
	ProjectID, InstanceID, EntityID string
}
