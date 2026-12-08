package contentdto

import "time"

// ArticleCategoryRowResp 是文章分类管理列表行。
type ArticleCategoryRowResp struct {
	ID               string
	ProjectID        string
	Title            string
	Slug             string
	ArchivePath      string
	Description      string
	FeaturedImage    string
	SortOrder        int
	ArticleCount     int
	Published        bool
	PublicURL        string
	PreviewURL       string
	EditPageURL      string
	HasCustomLanding bool
	InstanceID       string
	WorkbenchURL     string
}

// ArticleCategoryListPageResp 是文章分类管理整页视图数据。
type ArticleCategoryListPageResp struct {
	Title            string `view:"title"`
	ProjectID        string
	Projects         []OptionResp
	Keyword          string
	Rows             []ArticleCategoryRowResp
	Total            int
	Empty            bool
	Err              any
	PublishAvailable bool
	ClearFilterURL   string
	EditItem         *ArticleCategoryDrawerForm
}

// ArticleCategoryTemplateOption 是文章分类可选的落地页模板项。
type ArticleCategoryTemplateOption struct {
	ID           string
	Name         string
	DraftVersion int
	UpdatedAt    time.Time
}

// ArticleCategoryLandingView 与商品分类落地页卡片字段同构，共用同一份模板卡片。
type ArticleCategoryLandingView struct {
	Available         bool
	EntityType        string
	EntityID          string
	Kind              string
	ArchivePath       string
	InstanceID        string
	TemplateID        string
	Templates         []ArticleCategoryTemplateOption
	DefaultTemplateID string
	HasCustomLanding  bool
	Published         bool
	PublicURL         string
	PreviewURL        string
	WorkbenchURL      string
	ApplyURL          string
	PublishURL        string
	VisualURL         string
	ResetURL          string
}

// ArticleCategoryEditPageResp 是文章分类完整编辑页渲染数据。
type ArticleCategoryEditPageResp struct {
	ProjectID  string
	Form       ArticleCategoryDrawerForm
	Landing    ArticleCategoryLandingView
	CancelHref string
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
}

// ArticleCategoryDrawerResp 是文章分类新建/编辑抽屉渲染数据。
type ArticleCategoryDrawerResp struct {
	IsNew        bool
	InlineSelect bool
	Form         ArticleCategoryDrawerForm
}

// ArticleCategorySelectResp 是文章表单内就地新建分类后返回的局部下拉框数据。
type ArticleCategorySelectResp struct {
	CategoryOptions []ArticleCategoryOptionResp
	SelectedID      string
	SelectedIDs     []string
}

// ArticleCategoryVisualView 是进入分类可视化落地页工作台的跳转视图。
type ArticleCategoryVisualView struct {
	WorkbenchURL string
}
