package main

import (
	"reflect"

	admindto "go_wp/internal/module/admin/dto"
	aidto "go_wp/internal/module/ai/dto"
	blockdto "go_wp/internal/module/block/dto"
	cartdto "go_wp/internal/module/cart/dto"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	inventorydto "go_wp/internal/module/inventory/dto"
	maildto "go_wp/internal/module/mail/dto"
	mediadto "go_wp/internal/module/media/dto"
	navigationdto "go_wp/internal/module/navigation/dto"
	orderdto "go_wp/internal/module/order/dto"
	pagedto "go_wp/internal/module/page/dto"
	presentationdto "go_wp/internal/module/presentation/dto"
	productdto "go_wp/internal/module/product/dto"
	projectdto "go_wp/internal/module/project/dto"
	skilldto "go_wp/internal/module/skill/dto"
	userdto "go_wp/internal/module/user/dto"
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/internal/tools/writecontracts"
	"go_wp/pkg/response"
)

// browserJSONDeclarations 从第一方浏览器实际读取的 HTTP 出口登记类型。
func browserJSONDeclarations() ([]byte, error) {
	return generateDeclarations(wireHTTP, writecontracts.BrowserEndpoints(),
		typeSource{typ: reflect.TypeFor[response.Response](), name: "JSONResponse"},
		// 访客读取：购物车、订单、账号、商品与搜索。
		typeSource{typ: reflect.TypeFor[cartdto.CartSnapshot]()},
		typeSource{typ: reflect.TypeFor[orderdto.VisitorOrderListResp]()},
		typeSource{typ: reflect.TypeFor[orderdto.VisitorOrderDetailResp]()},
		typeSource{typ: reflect.TypeFor[orderdto.ReturnableResp]()},
		typeSource{typ: reflect.TypeFor[orderdto.VisitorReturnListResp]()},
		typeSource{typ: reflect.TypeFor[userdto.SiteSessionResp]()},
		typeSource{typ: reflect.TypeFor[userdto.AccountResp]()},
		typeSource{typ: reflect.TypeFor[userdto.SiteDevice]()},
		typeSource{typ: reflect.TypeFor[productdto.PublicVariantResp]()},
		typeSource{typ: reflect.TypeFor[productdto.PublicCatalogResp]()},
		typeSource{typ: reflect.TypeFor[productdto.PublicProductOptionsResp]()},
		typeSource{typ: reflect.TypeFor[contentcontract.PublicSearchData]()},
		// 后台与工作台读口；商品页面的 writeJson 也使用标准库编码器。
		typeSource{typ: reflect.TypeFor[mediadto.ListResp](), name: "MediaListResp"},
		typeSource{typ: reflect.TypeFor[mediadto.CategoryTreeNode]()},
		typeSource{typ: reflect.TypeFor[mediadto.VariantResp](), name: "MediaVariantResp"},
		typeSource{typ: reflect.TypeFor[productdto.ProductResp]()},
		typeSource{typ: reflect.TypeFor[productdto.CategoryResp]()},
		typeSource{typ: reflect.TypeFor[productdto.TagProductsListResp]()},
		typeSource{typ: reflect.TypeFor[productdto.PreviewVariantResp]()},
		typeSource{typ: reflect.TypeFor[admindto.RuleDomainDetail]()},
		typeSource{typ: reflect.TypeFor[inventorydto.TransferStockOptionResp]()},
		typeSource{typ: reflect.TypeFor[workbenchdto.NavigationCreateResp]()},
		typeSource{typ: reflect.TypeFor[workbenchdto.ArticleSearchItem]()},
		typeSource{typ: reflect.TypeFor[workbenchdto.ProductSearchItem]()},
		typeSource{typ: reflect.TypeFor[workbenchdto.NodePreviewResp]()},
		typeSource{typ: reflect.TypeFor[contentdto.CollectionSchemasResp]()},
		typeSource{typ: reflect.TypeFor[pagedto.PageResp]()},
		typeSource{typ: reflect.TypeFor[presentationdto.InstanceResp]()},
		typeSource{typ: reflect.TypeFor[presentationdto.PreviewInstanceResp]()},
		typeSource{typ: reflect.TypeFor[blockdto.CloneResp]()},
		typeSource{typ: reflect.TypeFor[maildto.AutomationItem]()},
		typeSource{typ: reflect.TypeFor[maildto.TemplateItem]()},
		typeSource{typ: reflect.TypeFor[aidto.FabHistoryResp]()},
		typeSource{typ: reflect.TypeFor[aidto.WorkbenchTurnsResp]()},
		typeSource{typ: reflect.TypeFor[aidto.WorkbenchBootstrapResp]()},
		typeSource{typ: reflect.TypeFor[aidto.WorkbenchTargetResp]()},
		typeSource{typ: reflect.TypeFor[aidto.TaskListCountsResp]()},
	)
}

// applicationJSONDeclarations 覆盖 jsonx 数据岛、固定事件和实际绑定的 JSON 写入。
func applicationJSONDeclarations() ([]byte, error) {
	return jsonDeclarations(wireJSONX,
		typeSource{typ: reflect.TypeFor[maildto.AutomationCanvasMeta]()},
		typeSource{typ: reflect.TypeFor[maildto.AutomationNodeItem]()},
		typeSource{typ: reflect.TypeFor[maildto.TemplateEditorMeta]()},
		typeSource{typ: reflect.TypeFor[aidto.FabStreamChunk]()},
		typeSource{typ: reflect.TypeFor[aidto.WorkbenchStreamChunk]()},
		typeSource{typ: reflect.TypeFor[aidto.WorkbenchStreamReq]()},
		typeSource{typ: reflect.TypeFor[aidto.BrowserClaimReq]()},
		typeSource{typ: reflect.TypeFor[aidto.BrowserResultReq]()},
		typeSource{typ: reflect.TypeFor[aidto.BrowserJobResp]()},
		typeSource{typ: reflect.TypeFor[aidto.BrowserAcceptedResp]()},
		typeSource{typ: reflect.TypeFor[aidto.BrowserObservation]()},
		typeSource{typ: reflect.TypeFor[aidto.BrowserAudit]()},
		typeSource{typ: reflect.TypeFor[aidto.BrowserHeading]()},
		typeSource{typ: reflect.TypeFor[aidto.BrowserRef]()},
		typeSource{typ: reflect.TypeFor[aidto.WorkbenchReplicaResp]()},
		typeSource{typ: reflect.TypeFor[aidto.WorkbenchFileImportResp]()},
		typeSource{typ: reflect.TypeFor[aidto.WorkbenchFileExportReq]()},
		typeSource{typ: reflect.TypeFor[skilldto.AnalysisInput]()},
		typeSource{typ: reflect.TypeFor[maildto.SaveAutomationReq]()},
		typeSource{typ: reflect.TypeFor[maildto.SaveAutomationLayoutReq]()},
		typeSource{typ: reflect.TypeFor[maildto.SaveTemplateReq]()},
		typeSource{typ: reflect.TypeFor[blockdto.CloneReq]()},
		typeSource{typ: reflect.TypeFor[mediadto.DeleteReq](), name: "MediaDeleteReq"},
		typeSource{typ: reflect.TypeFor[pagedto.BuildReq]()},
		typeSource{typ: reflect.TypeFor[pagedto.PublishReq]()},
		typeSource{typ: reflect.TypeFor[projectdto.SettingsPanelReq]()},
		typeSource{typ: reflect.TypeFor[projectdto.SeoScorePanelReq]()},
		typeSource{typ: reflect.TypeFor[projectdto.GlobalPanelReq]()},
		typeSource{typ: reflect.TypeFor[workbenchdto.DiagnosticsReq]()},
		typeSource{typ: reflect.TypeFor[workbenchdto.ArticleSearchReq]()},
		typeSource{typ: reflect.TypeFor[workbenchdto.ProductSearchReq]()},
		typeSource{typ: reflect.TypeFor[workbenchdto.NodePreviewReq]()},
		typeSource{typ: reflect.TypeFor[inventorydto.CreateTransferReq]()},
		typeSource{typ: reflect.TypeFor[inventorydto.StockImportCommitReq]()},
		typeSource{typ: reflect.TypeFor[navigationdto.UpdateEnvelope](), name: "NavigationTranslationsReq"},
		typeSource{typ: reflect.TypeFor[aidto.SaveModelsReq]()},
		typeSource{typ: reflect.TypeFor[productdto.UpdateReq](), name: "ProductUpdateReq"},
        typeSource{typ: reflect.TypeFor[orderdto.AdjustOrderItemsReq]()},
        typeSource{typ: reflect.TypeFor[orderdto.OrderVariantLookupItem]()},
		typeSource{typ: reflect.TypeFor[productdto.CreateTagReq]()},
		typeSource{typ: reflect.TypeFor[productdto.UpdateTagReq]()},
		typeSource{typ: reflect.TypeFor[productdto.CreateCategoryReq]()},
		typeSource{typ: reflect.TypeFor[productdto.UpdateCategoryReq]()},
		typeSource{typ: reflect.TypeFor[productdto.BulkPricingJSONReq]()},
		typeSource{typ: reflect.TypeFor[productdto.SaveVariantListReq]()},
		typeSource{typ: reflect.TypeFor[productdto.SetAttributeValuesReq]()},
		typeSource{typ: reflect.TypeFor[productdto.CreateAttributeReq]()},
		typeSource{typ: reflect.TypeFor[productdto.UpdateAttributeReq]()},
	)
}
