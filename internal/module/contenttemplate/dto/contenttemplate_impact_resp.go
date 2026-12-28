package contenttemplatedto

import enums "go_wp/internal/module/contenttemplate/enums"

// ContentTemplatePageRef 是模板引用面里的页面引用。
type ContentTemplatePageRef struct {
	Label  string
	Path   string
	Slots  []enums.LabelPair
	PageID string
}

// ContentTemplateInstanceRef 是模板引用面里的实例引用。
type ContentTemplateInstanceRef struct {
	Label  string
	Entity string
	Path   string
	Slots  []enums.LabelPair
}

// ContentTemplateImpactRow 是一套模板的引用汇总。
type ContentTemplateImpactRow struct {
	Pages     []ContentTemplatePageRef
	Instances []ContentTemplateInstanceRef
	Count     int
}
