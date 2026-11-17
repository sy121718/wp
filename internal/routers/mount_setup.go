package routers

import (
	"context"

	"github.com/gin-gonic/gin"

	adminhttp "go_wp/internal/module/admin/inbound/http"
	carthttp "go_wp/internal/module/cart/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	"go_wp/internal/module/inventory/outbound/orderstock"
	"go_wp/internal/module/inventory/outbound/purchasestock"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	pagehttp "go_wp/internal/module/page/inbound/http"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projecthttp "go_wp/internal/module/project/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
)

// setup 挂载各模块的路由、页面与入口；平台句柄已在 construct 阶段建好。
func (m *moduleSet) setup(debug bool) {
	p := m.p
	// AI 工具先登记：其注册器按已有名称跳过，必须让自带工具先占住名字。
	m.ai.Setup(p)
	m.admin.Setup(p, debug, adminhttp.AdminPageDeps{Pages: m.pages, Dict: m.sysconfig.Service})
	m.sysconfig.Setup(p)
	m.artifacts.Setup(p)
	m.publications.Setup(p)
	m.blueprints.Setup(p)
	m.builds.Setup(p)
	m.plugins.Setup(p)
	m.masterdata.Setup(p)
	m.members.Setup(p)
	m.orders.Setup(orderhttp.OrderSetupDeps{
		Platform:   p,
		Projects:   m.projects.Service,
		Products:   m.products.Service,
		Warehouses: orderstock.NewWarehouseSource(m.inventories.Service),
		Dict:       m.sysconfig.Service,
		StockAlerts: func(ctx context.Context, projectID string) (int, error) {
			res, err := m.inventories.Service.StockAlert(ctx, projectID)
			if err != nil {
				return 0, err
			}
			return int(res.Alert), nil
		},
		PublicMiddleware: []gin.HandlerFunc{
			userhttp.VisitorIdentityMiddleware(m.users.Service),
			userhttp.VisitorCSRFMiddleware(),
		},
	})
	m.carts.Setup(carthttp.CartSetupDeps{Platform: p, Users: m.users.Service})
	m.content.Setup(contenthttp.ContentSetupDeps{
		Platform: p,
		Projects: m.projects.Service, Templates: m.templates.Service, Pages: m.pages,
		Instances: m.presentations.Service, SearchProducts: m.products.Service, PublishedEntities: m.presentations.Service,
	})
	m.comments.Setup(p, m.projects.Service)
	m.analytics.Setup(p, m.projects.Service)
	m.workbench.Setup(workbenchhttp.WorkbenchSetupDeps{
		Platform: p, Orders: m.orders.Service, Analytics: m.analytics.Service,
		PageKinds: m.pages, Currencies: m.sysconfig.Service,
	})
	if err := m.users.Setup(userhttp.UserSetupDeps{
		Platform: p,
		Orders:   m.orders.Service, Growth: m.orders.Service, Segments: m.orders.Service,
		Rfm: m.orders.Service, Cohort: m.orders.Service,
		Projects: m.projects.Service, Membership: m.members.Service,
		MembershipAdmin: m.members.Service, MembershipTiers: m.members.Service,
	}); err != nil {
		panic(err)
	}
	m.projects.Setup(projecthttp.ProjectSetupDeps{
		Platform: p, Pages: m.pages, Blocks: m.blocks.Service, Dict: m.sysconfig.Service,
	})
	m.media.Setup(p)
	m.mail.Setup(p)
	m.webhooks.Setup(p)
	m.inventories.Setup(inventoryhttp.InventorySetupDeps{
		Platform: p, Projects: m.projects.Service, Products: m.products.Service,
	})
	m.purchases.Setup(purchasehttp.PurchaseSetupDeps{
		Platform: p,
		Stock:    purchasestock.New(m.inventories.Service, m.inventories.Service, m.inventories.Service),
		Projects: m.projects.Service, Catalog: purchasestock.NewCatalog(m.products.Service, m.inventories.Service),
	})
	m.products.Setup(producthttp.ProductSetupDeps{
		Platform: p,
		Projects: m.projects.Service, Templates: m.templates.Service, Presentations: m.presentations.Service,
		Pages: m.pages, Content: m.content.Service,
	})
	m.templates.Setup(contenttemplatehttp.ContentTemplateSetupDeps{
		Platform: p,
		Projects: m.projects.Service, Products: m.products.Service, Contents: m.content.Service,
	})
	m.blocks.Setup(p, m.pages)
	m.navigation.Setup(navigationhttp.NavigationSetupDeps{Platform: p, Blocks: m.blocks.Service})
	m.pageMod.Setup(pagehttp.PageSetupDeps{Platform: p})
	m.presentations.Setup(presentationhttp.PresentationSetupDeps{Platform: p})
	if err := m.builds.RegisterExecutors(m.pages, m.presentations.Service); err != nil {
		panic(err)
	}
}
