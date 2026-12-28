package mediadto

// MediaEditPageResp 是媒体编辑页的渲染数据：附件事实与分类候选。
type MediaEditPageResp struct {
	Title string `view:"title"`

	ID       uint64
	FileName string
	FileType string
	MimeType string
	FileSize int64
	// FileSizeText 是模板直接展示的格式化大小，避免在模板里做单位换算。
	FileSizeText string
	URL          string
	CreateTime   string
	CategoryID   uint64
	Alt          string
	Caption      string
	Description  string

	Categories []MediaCategoryOption
}

// MediaCategoryOption 是编辑页分类下拉的一项：名称 + 层级事实，缩进由模板决定。
type MediaCategoryOption struct {
	ID    uint64
	Name  string
	Depth int
}

// MediaEditQuery 是媒体编辑页的查询串：只按附件 id 定位。
type MediaEditQuery struct {
	ID uint64 `form:"id" binding:"required"`
}

// MediaEditForm 是媒体编辑页的标准表单：只改名称 / 分类 / 文案字段。
type MediaEditForm struct {
	ID          uint64 `form:"id" binding:"required"`
	FileName    string `form:"fileName" binding:"max=255"`
	CategoryID  uint64 `form:"categoryId"`
	Alt         string `form:"alt" binding:"max=500"`
	Title       string `form:"title" binding:"max=500"`
	Description string `form:"description" binding:"max=2000"`
}

type MediaPageResp struct {
	OptimizationEnabled bool
	Title               string `view:"title"`

	JSVer string `view:"jsVer"`

	// 上传限制包含原始字节数、显示大小、扩展名与原生 accept 属性。
	MaxBytes    int64  `view:"maxBytes"`
	MaxSize     string `view:"maxSize"`
	AllowedExts string `view:"allowedExts"`
	AcceptAttr  string `view:"acceptAttr"`
}
