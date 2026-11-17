package service

import (
	"context"

	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	pagecontract "go_wp/internal/module/page/contract"
	plugincontract "go_wp/internal/module/plugin/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
)

type Translate func(key string) string

type NavigationPickerPort interface {
	List(ctx context.Context, req *navigationdto.ListReq) (list []*navigationdto.NavigationResp, err error)
	Create(ctx context.Context, req *navigationdto.CreateReq) (res *navigationdto.NavigationResp, err error)
}

type Service struct {
	pages            pagecontract.PageService
	projects         projectcontract.ProjectService
	blocks           blockcontract.BlockService
	contentTemplates contenttemplatecontract.ContentTemplateService
	products         productcontract.ProductDataSource
	navigations      NavigationPickerPort
	plugins          plugincontract.PluginService
}

// New 组合工作台的读取与渲染依赖：全部为别的模块交出的成品能力，
// 本模块没有自己的表，因此不接数据库句柄。
func New(pages pagecontract.PageService, projects projectcontract.ProjectService,
	blocks blockcontract.BlockService, contentTemplates contenttemplatecontract.ContentTemplateService,
	products productcontract.ProductDataSource) *Service {
	return &Service{
		pages: pages, projects: projects, blocks: blocks,
		contentTemplates: contentTemplates, products: products,
	}
}

// WorkbenchLinkDeps 是工作台的晚接依赖：导航选择器与插件能力。
type WorkbenchLinkDeps struct {
	Navigation NavigationPickerPort
	Plugins    plugincontract.PluginService
}

// Link 接齐工作台的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d WorkbenchLinkDeps) {
	if s == nil {
		return
	}
	if d.Navigation != nil {
		s.navigations = d.Navigation
	}
	if d.Plugins != nil {
		s.plugins = d.Plugins
	}
}

func (s *Service) NavigationPicker() NavigationPickerPort {
	if s == nil {
		return nil
	}
	return s.navigations
}

func (s *Service) ContentTemplatesReady() bool {
	return s != nil && s.contentTemplates != nil
}
