package contenttemplatedto

import (
	enums "go_wp/internal/module/contenttemplate/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"
)

type TemplatePageRefResp struct {
	Label string
	Path  string
	// Slots 是槽位事实（key + 兜底），由模板取词。
	Slots []enums.LabelPair
	URL   string
}

type TemplateInstanceRefResp struct {
	Label  string
	Entity string
	Path   string
	// Slots 是槽位事实（key + 兜底），由模板取词。
	Slots []enums.LabelPair
}

type TemplateListRowResp struct {
	ID           string
	Name         string
	EntityType   string
	TemplateRole string
	DraftVersion int64

	UpdatedAt utils.JSONTime

	IsStructure bool

	Type      enums.LabelPair
	Role      enums.LabelPair
	IsDefault bool

	Priority          int
	HasConditions     bool
	CondCategoryCount int
	CondBrandCount    int
	CondTagCount      int
	CategoryIDsRaw    string
	BrandIDsRaw       string
	TagsRaw           string

	EditURL string

	// SampleNote 是「没有可视化编辑入口」的原因事实（key + 兜底），由模板取词。
	SampleNote facing.Msg

	RefPages         []TemplatePageRefResp
	RefInstances     []TemplateInstanceRefResp
	RefCount         int
	RefPageCount     int
	RefInstanceCount int
}

// TemplateConditionsDrawerResp 是内容模板分发条件抽屉表单的渲染数据。
type TemplateConditionsDrawerResp struct {
	ProjectID      string
	ID             string
	Name           string
	CategoryIDsRaw string
	BrandIDsRaw    string
	TagsRaw        string
	Priority       int
}

// ContentTemplateFormPageResp 是新建文章详情模板独立页的渲染数据。
type ContentTemplateFormPageResp struct {
	SelectedProject string
	CancelHref      string
}

type ContentTemplatesPageResp struct {
	Title string

	Projects        []projectcontract.ProjectResp
	SelectedProject string

	EntityType string
	Category   string

	// Err 是列表取数失败的错误事实（key + 兜底），由模板取词。
	Err facing.Msg

	Ready bool

	Templates     []TemplateListRowResp
	TemplateCount int

	ImpactAvailable bool

	// ImpactNote 是引用面「查不出 / 可能不完整」的提示事实，由模板取词。
	ImpactNote facing.Msg

	// MineOnly 为真时按「分配给我」取词；BasePath 是筛选/重置的规范路径。
	MineOnly bool
	BasePath string
}
