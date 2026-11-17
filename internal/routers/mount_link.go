package routers

import (
	blockservice "go_wp/internal/module/block/service"
	ctports "go_wp/internal/module/contenttemplate/outbound/ports"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	inventoryservice "go_wp/internal/module/inventory/service"
	mediaservice "go_wp/internal/module/media/service"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	workbenchservice "go_wp/internal/module/workbench/service"
)

// link 回接共享实例与真环回边；所有模块构造完成后、挂载路由之前执行。
func (m *moduleSet) link(a *assembly) {
	m.inventories.Link(inventoryservice.InventoryLinkDeps{
		VariantWarehouseStocks: m.products.Service,
	})
	m.media.Link(mediaservice.MediaLinkDeps{
		Page: m.pages, Presentation: m.presentations.Service,
	})
	m.blocks.Link(blockservice.BlockLinkDeps{
		StalePropagator: m.pages.PropagateBlockStale,
		ReferenceSources: &blockservice.BlockReferenceSources{
			Pages:         m.pages,
			Templates:     m.templates.Service,
			Presentations: m.presentations.Service,
			Projects:      m.projects.Service,
		},
	})
	m.products.Link(producthttp.ProductLinkDeps{
		Inventory:             m.inventories.Service,
		PurchaseChecker:       m.orders.Service,
		DependencyInvalidator: a.fanout,
		Templates:             m.templates.Service,
		Presentations:         m.presentations.Service,
		PublishedPages:        m.pages,
	})
	m.products.RegisterSources(m.content.Entities, m.content.Collections)
	m.templates.Link(contenttemplateservice.ContentTemplateLinkDeps{
		Invalidator: ctports.NewDependencyInvalidator(a.fanout),
		Pages:       m.pages,
		Instances:   m.presentations.Service,
	})
	m.projects.Link(projectservice.ProjectLinkDeps{
		StructureTemplates: ctports.NewStructureTemplateOptions(m.templates.Service),
		TemplateExistence:  m.templates.Service,
		LocaleRetire:       m.pages,
	})
	m.workbench.Link(workbenchservice.WorkbenchLinkDeps{
		Navigation: m.navigation.Service, Plugins: m.plugins.Service,
	})
	if err := m.navigation.Link(navigationhttp.NavigationLinkDeps{
		Fanout: a.fanout, Pages: m.pages, Instances: m.presentations.Service,
		Blocks: m.blocks.Service, Contents: m.content.Service, Builds: m.builds.Service,
	}); err != nil {
		panic(err)
	}
}
