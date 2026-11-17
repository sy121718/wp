package routers

import (
	"gorm.io/gorm"

	adminhttp "go_wp/internal/module/admin/inbound/http"
	aihttp "go_wp/internal/module/ai/inbound/http"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	artifacthttp "go_wp/internal/module/artifact/inbound/http"
	blockhttp "go_wp/internal/module/block/inbound/http"
	blueprinthttp "go_wp/internal/module/blueprint/inbound/http"
	buildhttp "go_wp/internal/module/build/inbound/http"
	carthttp "go_wp/internal/module/cart/inbound/http"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	mediahttp "go_wp/internal/module/media/inbound/http"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	pagehttp "go_wp/internal/module/page/inbound/http"
	pageservice "go_wp/internal/module/page/service"
	pluginhttp "go_wp/internal/module/plugin/inbound/http"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projecthttp "go_wp/internal/module/project/inbound/http"
	publicationhttp "go_wp/internal/module/publication/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookhttp "go_wp/internal/module/webhook/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	"go_wp/pkg/platform"
)

// moduleSet 保存一次启动内各阶段共享的模块实例与平台句柄。
type moduleSet struct {
	db *gorm.DB

	p     *platform.Platform
	pages *pageservice.Service

	admin         *adminhttp.AdminModule
	projects      *projecthttp.ProjectModule
	artifacts     *artifacthttp.ArtifactModule
	publications  *publicationhttp.PublicationModule
	media         *mediahttp.MediaModule
	blueprints    *blueprinthttp.BlueprintModule
	builds        *buildhttp.BuildModule
	mail          *mailhttp.MailModule
	webhooks      *webhookhttp.WebhookModule
	plugins       *pluginhttp.PluginModule
	masterdata    *masterdatahttp.MasterDataModule
	content       *contenthttp.ContentModule
	templates     *contenttemplatehttp.ContentTemplateModule
	blocks        *blockhttp.BlockModule
	navigation    *navigationhttp.NavigationModule
	products      *producthttp.ProductModule
	inventories   *inventoryhttp.InventoryModule
	members       *membershiphttp.MembershipModule
	users         *userhttp.UserModule
	sysconfig     *sysconfighttp.SysConfigModule
	orders        *orderhttp.OrderModule
	purchases     *purchasehttp.PurchaseModule
	pageMod       *pagehttp.PageModule
	presentations *presentationhttp.PresentationModule
	carts         *carthttp.CartModule
	comments      *commenthttp.CommentModule
	analytics     *analyticshttp.AnalyticsModule
	ai            *aihttp.AIModule
	workbench     *workbenchhttp.WorkbenchModule
}
