package productdto

type ProductChangesReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	ID        string `form:"id" binding:"required,uuid"`
	Page      int    `form:"page" binding:"min=0"`
}

type ScorePanelReq struct {
	SiteID    string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`
	ProjectID string `form:"projectId" json:"projectId" binding:"required"`
	ID        string `form:"id" json:"id" binding:"required"`
}

type DetailTemplatePreviewReq struct {
	ProjectID  string `form:"projectId"`
	ProductID  string `form:"productId"`
	TemplateID string `form:"templateId"`
}

type ProductNewPageReq struct {
	ProjectID string `form:"project"`
}

type ProductListPageReq struct {
	Sort        string   `form:"sort" binding:"omitempty,oneof=priceAsc priceDesc"`
	ProjectID   string   `form:"project"`
	Keyword     string   `form:"keyword"`
	Statuses    []string `form:"status"`
	CategoryIDs []string `form:"categoryId"`
	BrandIDs    []string `form:"brandId"`
	TagIDs      []string `form:"tagId"`
	// AttrKey / AttrValue 是按变体选项筛商品（如 颜色=黑）：两者都给了才生效。
	AttrKey   string `form:"attrKey"`
	AttrValue string `form:"attrValue"`
	Page      int    `form:"page"`
}

type ProductExportReq struct {
	ProductListPageReq
	Format string   `form:"format"`
	Fields []string `form:"fields"`
	IDs    []string `form:"ids"`
}

type ProductDetailPageReq struct {
	SiteID    string `query:"siteId,trim"`
	ProjectID string `form:"project"`

	ProductID string `form:"product"`
}

type LaunchPublicationReq struct {
	ProjectID string `form:"project" binding:"required,uuid"`
	ProductID string `form:"product" binding:"required,uuid"`
}

type ProductEditPageReq struct {
	SiteID    string `query:"siteId,trim"`
	ProjectID string `form:"project"`

	ProductID string `form:"product"`

	// Lang 是当前编辑语种：非主语言时编辑页锁定非本地化字段、只解锁可翻译槽位。
	Lang string `form:"lang"`
}

// TaxonomyEntityPageReq 是主数据（属性 / 分类 / 品牌 / 标签）新建与编辑页的查询参数。
type TaxonomyEntityPageReq struct {
	ProjectID string `form:"project"`
	ID        string `form:"id"`
	SiteID    string `query:"siteId,trim"`
	Drawer    bool   `query:"drawer,checkbox=1"`
}

// ProductDetailTemplateNewPageReq 是命名模板独立新建页的查询串：商品是可选上下文。
type ProductDetailTemplateNewPageReq struct {
	ProjectID string `form:"project"`

	ProductID string `form:"product"`
}

type ProductDetailTemplatePageReq struct {
	ProjectID string `form:"project"`

	ProductID string `form:"product" binding:"required"`
	SiteID    string `query:"siteId,trim"`
}

type ProductPreviewFrameReq struct {
	ProjectID string `form:"project"`
	ProductID string `form:"productId"`
}

// ProductTemplatePreviewReq 是「前端模板绑定」预览帧的查询参数。
type ProductTemplatePreviewReq struct {
	Project  string `form:"project"`
	Role     string `form:"role"`
	Template string `form:"template"`
}

// ProductAssignQueryReq 是商品分配抽屉的查询参数。
type ProductAssignQueryReq struct {
	ProjectID string `form:"projectId"`
	RecordID  string `form:"recordId"`
}

type VariantImportReq struct {
	ProjectID string `form:"project" binding:"required,uuid"`
	ProductID string `form:"product" binding:"required,uuid"`
}

type VariantFormReq struct {
	VariantImportReq
	ID string `form:"id" binding:"required,uuid"`
}
