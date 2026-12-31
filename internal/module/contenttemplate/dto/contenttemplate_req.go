package contenttemplatedto

import json "go_wp/pkg/jsonx"

type CreateReq struct {
	// StructurePreset 仅由服务端解析内置页眉页脚后设置，普通创建接口不可绑定。
	StructurePreset bool   `json:"-" form:"-"`
	EntityType      string `json:"entityType" form:"entityType" binding:"required"`
	Name            string `json:"name" form:"name" binding:"required"`

	TemplateRole  string          `json:"templateRole" form:"templateRole"`
	DraftDocument json.RawMessage `json:"draftDocument" form:"draftDocument" binding:"required"`

	Conditions json.RawMessage `json:"conditions,omitempty" form:"conditions"`
	Priority   int             `json:"priority,omitempty" form:"priority"`
	FromFields bool            `json:"fromFields,omitempty" form:"fromFields"`

	ProjectID string `json:"projectId" form:"projectId"`
}

// UpdateConditionsReq 更新模板的条件分发规则（分类/品牌/标签）与优先级。
type UpdateConditionsReq struct {
	ID          string `json:"id" form:"id" binding:"required"`
	ProjectID   string `json:"projectId" form:"projectId"`
	CategoryIDs string `json:"categoryIds" form:"categoryIds"`
	BrandIDs    string `json:"brandIds" form:"brandIds"`
	Tags        string `json:"tags" form:"tags"`
	Priority    int    `json:"priority" form:"priority"`
}

// ConditionsFormQueryReq 是分发条件抽屉表单的查询参数。
type ConditionsFormQueryReq struct {
	ProjectID string `form:"projectId"`
	ID        string `form:"id" binding:"required"`
}

type UpdateReq struct {
	ID              string          `json:"id" form:"id" binding:"required"`
	DraftDocument   json.RawMessage `json:"draftDocument" form:"draftDocument" binding:"required"`
	ExpectedVersion int64           `json:"expectedVersion" form:"expectedVersion"`
}

type DeleteReq struct {
	ID string `json:"id" form:"id" binding:"required"`
}

// DeleteForm 是删除端点的原生表单输入：id 表示单条，ids 表示批量，两者互斥。
//
// 空项与非法 UUID 不在这里过滤，由 service 整批拒绝，不静默跳过。
type DeleteForm struct {
	ID  string   `form:"id"`
	IDs []string `form:"ids"`
}

type BulkDeleteReq struct {
	IDs []string `json:"ids" form:"ids"`
}

// ActivationScope 由设置入口指定，普通模板管理入口不接收客户端提供的作用域。
type ActivationScope struct {
	ProjectID    string
	EntityType   string
	TemplateRole string
}

type ActivateReq struct {
	Scope *ActivationScope `json:"-" form:"-"`
	ID    string           `json:"id" form:"id" binding:"required"`
}

// ArticleTemplateCreateReq 是内容模板页「新建文章详情模板」的表单：
// 只收工程与名称，文档由服务端给出默认文章结构。
type ArticleTemplateCreateReq struct {
	ProjectID string `form:"project" binding:"required"`
	Name      string `form:"name" binding:"required"`
}

// TemplateCreateFormReq 是统一模板中心「新建模板」的表单：
// 按实体类型与模板角色选择服务端预设骨架，进入工作台继续可视化编排。
type TemplateCreateFormReq struct {
	ProjectID    string `form:"project" binding:"required"`
	Name         string `form:"name" binding:"required"`
	EntityType   string `form:"entityType" binding:"required"`
	TemplateRole string `form:"templateRole"`
	FromFields   bool   `form:"fromFields"`
	HeaderPreset string `form:"headerPreset" binding:"max=160"`
	FooterPreset string `form:"footerPreset" binding:"max=160"`
}

type GetReq struct {
	ProjectID string `form:"projectId"`
	ID        string `form:"id" binding:"required"`
}

// ContentTemplateAssignFormReq 是内容模板分配表单：管理员与角色都可多选。
type ContentTemplateAssignFormReq struct {
	ProjectID string   `form:"projectId"`
	RecordID  string   `form:"recordId"`
	AdminIDs  []uint64 `form:"adminIds"`
	RoleCodes []string `form:"roleCodes"`
}

type ListReq struct {
	EntityType string `form:"entityType"`

	ProjectID string `form:"project" json:"projectId"`

	// IDs 是页面可见范围过滤，只由服务端填充。
	IDs []string `form:"-" json:"-"`
}

type ImpactReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
}

// ContentTemplatesPageQueryReq 是内容模板管理页的查询串。
type ContentTemplatesPageQueryReq struct {
	Project    string `form:"project"`
	EntityType string `form:"entityType"`
	Category   string `form:"category"`
}

// ContentTemplateEditPageQueryReq 是内容模板编辑入口的查询串。
type ContentTemplateEditPageQueryReq struct {
	ID        string `form:"id"`
	EntityID  string `form:"entityId"`
	ProjectID string `form:"projectId"`
	Project   string `form:"project"`
}

// ContentTemplateAssignQueryReq 是内容模板分配抽屉的查询参数。
type ContentTemplateAssignQueryReq struct {
	ProjectID string `form:"projectId"`
	RecordID  string `form:"recordId"`
}

type ThemeDraftsReq struct {
	ProjectID string   `form:"projectId" binding:"required,uuid"`
	IDs       []string `form:"ids" binding:"required,min=1,max=80,dive,uuid"`
}
