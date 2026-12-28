package productcontract

import (
	"context"

	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/openapi"
)

type CatalogScope struct {
	PricingEnabled, BundleEnabled bool
	Projects                      []projectcontract.ProjectResp
	ProjectID                     string
}

type (
	CategoryResp         = productdto.CategoryResp
	ListVariantOptionReq = productdto.ListVariantOptionReq
	VariantOptionResp    = productdto.VariantOptionResp
)

type ListReq = productdto.ListReq

type ProductService interface {
	SavePurchaseRule(context.Context, *productdto.PurchaseRuleSaveReq) error
	SaveBundleItemRule(context.Context, *productdto.BundleItemRuleReq) error
	PurchaseRuleEditor(context.Context, *productdto.PurchaseOptionsReq) (*productdto.PurchaseOptionsResp, error)
	AdminPurchaseOptions(context.Context, *productdto.PurchaseOptionsReq) (*productdto.PurchaseOptionsResp, error)
	BasicProductReader
	PublicVariantReader
	PublicCatalogReader
	PublicProductOptionsReader
	CatalogProductQueries
	CatalogTaxonomyQueries
	QueryDetailTemplatePanel(context.Context, string, string) (DetailTemplatePanelFacts, error)
	QueryDetailTemplatePicker(context.Context, string) ([]DetailTemplateCandidateView, string, error)
	ResolveCatalogScope(context.Context, string) (*CatalogScope, error)

	ProductDataSource

	CheckoutSnapshotPort

	Create(ctx context.Context, req *productdto.CreateReq) (res *productdto.ProductResp, err error)
	DraftCopy(context.Context, *productdto.DraftCopyReq, string, bool) (*openapi.Mutation, error)
	Update(ctx context.Context, req *productdto.UpdateReq) (res *productdto.ProductResp, err error)
	Get(ctx context.Context, req *productdto.GetReq) (res *productdto.ProductResp, err error)
	List(ctx context.Context, req *productdto.ListReq) (list []*productdto.ProductResp, err error)

	CountProducts(ctx context.Context, req *productdto.ListReq) (n int64, err error)
	// ProductStatusCounts 按状态聚合列表页当前筛选下的商品数（"" 键为不限状态的总数）。
	ProductStatusCounts(ctx context.Context, req *productdto.ListReq) (map[string]int64, error)
	Delete(ctx context.Context, req *productdto.DeleteReq) (err error)

	// UpdateStatus 是行内快捷上下架 / 归档；上架同样过可发布校验。
	UpdateStatus(ctx context.Context, req *productdto.ProductStatusReq) (err error)
	// BulkUpdateStatus 批量上下架；BulkUpdateCategory 批量改分类（空列表即清空）。
	BulkUpdateStatus(ctx context.Context, req *productdto.BulkProductStatusReq) (res *productdto.BulkResultResp, err error)
	BulkUpdateCategory(ctx context.Context, req *productdto.BulkProductCategoryReq) (res *productdto.BulkResultResp, err error)

	// ProductPriceAdjustments 是商品详情「调价历史」Tab 的数据源。
	ProductPriceAdjustments(ctx context.Context, projectID, productID string, limit int) ([]*productdto.ProductPriceAdjustmentRowResp, error)

	BulkDeleteProducts(ctx context.Context, req *productdto.BulkDeleteReq) (res *productdto.BulkResultResp, err error)
	BulkDeleteProductCategories(ctx context.Context, req *productdto.BulkDeleteReq) (res *productdto.BulkResultResp, err error)
	BulkDeleteProductBrands(ctx context.Context, req *productdto.BulkDeleteReq) (res *productdto.BulkResultResp, err error)
	BulkDeleteProductAttributes(ctx context.Context, req *productdto.BulkDeleteReq) (res *productdto.BulkResultResp, err error)
	BulkDeleteProductTags(ctx context.Context, req *productdto.BulkDeleteReq) (res *productdto.BulkResultResp, err error)

	ApplySelectedPricing(ctx context.Context, selection *productdto.BulkPricingJSONReq, operatorID string) error

	// SettingsPageFacts 聚合商品设置页的业务事实（工程选择、设置与前端模板绑定）。
	SettingsPageFacts(ctx context.Context, rawProject string) (res *productdto.ProductSettingsPageResp, err error)

	// BindFrontTemplate 设默认商品详情/列表模板并写设置审计。
	BindFrontTemplate(ctx context.Context, req *productdto.ProductTemplateBindFormReq, operatorID uint64, operatorName string) (err error)

	AddRating(ctx context.Context, req *productdto.AddRatingReq) (res *productdto.RatingResp, err error)
	ListRatings(ctx context.Context, req *productdto.ListRatingsReq) (res *productdto.RatingResp, err error)
	DeleteRating(ctx context.Context, req *productdto.DeleteRatingReq) (res *productdto.RatingResp, err error)

	CreateVariant(ctx context.Context, req *productdto.CreateVariantReq) (res *productdto.VariantResp, err error)
	QuickUpdateVariant(ctx context.Context, form *productdto.VariantQuickEditFormReq, operatorID string) error
	UpdateVariant(ctx context.Context, req *productdto.UpdateVariantReq) (res *productdto.VariantResp, err error)
	DeleteVariant(ctx context.Context, req *productdto.DeleteVariantReq) (err error)

	GenerateVariants(ctx context.Context, req *productdto.GenerateVariantsReq) (res *productdto.GenerateVariantsResp, err error)

	PreviewVariantCombinations(ctx context.Context, req *productdto.PreviewVariantReq) (res *productdto.PreviewVariantResp, err error)
	SaveVariantList(ctx context.Context, req *productdto.SaveVariantListReq) (res *productdto.SaveVariantListResp, err error)

	CreateAttribute(ctx context.Context, req *productdto.CreateAttributeReq) (res *productdto.AttributeResp, err error)
	UpdateAttribute(ctx context.Context, req *productdto.UpdateAttributeReq) (res *productdto.AttributeResp, err error)
	SetAttributeValues(ctx context.Context, req *productdto.SetAttributeValuesReq) (res *productdto.AttributeResp, err error)
	GetAttribute(ctx context.Context, req *productdto.GetAttributeReq) (res *productdto.AttributeResp, err error)
	ListAttributes(ctx context.Context, req *productdto.ListAttributeReq) (list []*productdto.AttributeResp, err error)

	CountAttributes(ctx context.Context, req *productdto.ListAttributeReq) (n int64, err error)
	DeleteAttribute(ctx context.Context, req *productdto.DeleteAttributeReq) (err error)

	CreateCategory(ctx context.Context, req *productdto.CreateCategoryReq) (res *productdto.CategoryResp, err error)
	UpdateCategory(ctx context.Context, req *productdto.UpdateCategoryReq) (res *productdto.CategoryResp, err error)
	GetCategory(ctx context.Context, req *productdto.GetCategoryReq) (res *productdto.CategoryResp, err error)

	ListCategories(ctx context.Context, req *productdto.ListCategoryReq) (list []*productdto.CategoryResp, err error)

	CountCategories(ctx context.Context, req *productdto.ListCategoryReq) (n int64, err error)

	ListCategoryPage(ctx context.Context, req *productdto.ListCategoryPageReq) (res *productdto.CategoryListResp, err error)
	DeleteCategory(ctx context.Context, req *productdto.DeleteCategoryReq) (err error)

	CreateBrand(ctx context.Context, req *productdto.CreateBrandReq) (res *productdto.BrandResp, err error)
	UpdateBrand(ctx context.Context, req *productdto.UpdateBrandReq) (res *productdto.BrandResp, err error)
	GetBrand(ctx context.Context, req *productdto.GetBrandReq) (res *productdto.BrandResp, err error)
	ListBrands(ctx context.Context, req *productdto.ListBrandReq) (list []*productdto.BrandResp, err error)

	CountBrands(ctx context.Context, req *productdto.ListBrandReq) (n int64, err error)
	DeleteBrand(ctx context.Context, req *productdto.DeleteBrandReq) (err error)

	CreateTag(ctx context.Context, req *productdto.CreateTagReq) (res *productdto.TagResp, err error)
	UpdateTag(ctx context.Context, req *productdto.UpdateTagReq) (res *productdto.TagResp, err error)
	GetTag(ctx context.Context, req *productdto.GetTagReq) (res *productdto.TagResp, err error)
	ListTags(ctx context.Context, req *productdto.ListTagReq) (list []*productdto.TagResp, err error)

	CountTags(ctx context.Context, req *productdto.ListTagReq) (n int64, err error)

	ListTagProducts(ctx context.Context, req *productdto.ListTagProductsReq) (*productdto.TagProductsListResp, error)
	DeleteTag(ctx context.Context, req *productdto.DeleteTagReq) (err error)

	ListTagRuleTypes(ctx context.Context) (list []*productdto.TagRuleTypeResp)

	RecalcTags(ctx context.Context, req *productdto.RecalcTagsReq) (res *productdto.RecalcTagsResp, err error)

	PreviewPricing(ctx context.Context, req *productdto.PricingPreviewReq) (res *productdto.PricingPreviewResp, err error)
	ImportDrafts(ctx context.Context, req *productdto.ImportDraftsReq, preview bool) (*productdto.ImportDraftsResp, error)
	PriceBySKU(ctx context.Context, req *productdto.PricingApplyReq, preview bool) (*productdto.SKUPriceResp, error)
	ApplyPricing(ctx context.Context, req *productdto.PricingApplyReq) (res *productdto.PricingApplyResp, err error)

	ListPricingRuleTypes(ctx context.Context) (list []*productdto.PricingRuleTypeResp)
	ListPricingRoundingOptions(ctx context.Context) (list []*productdto.PricingRoundingOptionResp)

	ListPriceAdjustments(ctx context.Context, req *productdto.ListPriceAdjustmentReq) (list []*productdto.PriceAdjustmentResp, err error)
	GetPriceAdjustment(ctx context.Context, req *productdto.GetPriceAdjustmentReq) (res *productdto.PriceAdjustmentResp, err error)

	RegisterEntityTypes(reg source.EntitySourceRegistry) error

	ListVariantOptions(ctx context.Context, req *productdto.ListVariantOptionReq) (list []*productdto.VariantOptionResp, err error)

	// 阶段 D：套装明细与商品设置。
	BundleItems(ctx context.Context, projectID, bundleProductID string) ([]*productdto.BundleItemResp, error)
	SaveBundleSelection(ctx context.Context, req *productdto.SaveBundleFormReq) error
	SaveBundleConfig(ctx context.Context, req *productdto.BundleConfigFormReq) error
	GetProductSettings(ctx context.Context, projectID string) (*productdto.ProductSettingsResp, error)
	SaveProductSettings(ctx context.Context, projectID string, in *productdto.ProductSettingsResp, operatorID, operatorName string) error
	BelowCostWarning(ctx context.Context, projectID string, variants []*productdto.VariantResp) []string

	// SampleProductID 返回模板预览用的样例商品（优先已发布）；工程内没有商品时返空串。
	SampleProductID(ctx context.Context, projectID string) (string, error)
	SynthesizeVariantsFromSKUs(ctx context.Context, req *productdto.SynthesizeVariantsReq) (*productdto.SaveVariantListResp, error)
	BundleCandidates(ctx context.Context, projectID, excludeProductID string) ([]*productdto.BundleCandidateResp, error)
	ProductEditPageResp(ctx context.Context, projectID, productID string, checkStock bool) (*productdto.EditPageResp, error)
	BulkUpdateVariantPrices(ctx context.Context, req *productdto.BulkVariantPriceReq) error
}
