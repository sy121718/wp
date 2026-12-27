// Package commerceport 定义构建期的电商业务扩展键与窄端口。
// pkg/builder/core 只提供泛型扩展槽存储，不认识商品、结算等业务概念。
package commerceport

import (
	"context"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/i18n"
)

const CollectionSourceProduct = "content:product"

type catalogSiteKey struct{}

// WithCatalogSite 仅在正式编译中传递可信站点，不接受组件或访客指定站点。
// 未注入表示工程预览，已注入但缺少站点时不能回退到工程全集。
func WithCatalogSite(ctx context.Context, siteID string) context.Context {
	return context.WithValue(ctx, catalogSiteKey{}, siteID)
}

func CatalogSite(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	siteID, ok := ctx.Value(catalogSiteKey{}).(string)
	return siteID, ok
}

type ProductDataSource interface {
	source.CollectionResolver
	source.CollectionSchemaProvider
	source.CollectionFilterOptionsProvider
}

// CommerceSettings 是编译期需要的商品展示口径：目录模式与新品标。
type CommerceSettings struct {
	CatalogMode  bool
	NewBadgeDays int
}

type CommerceSettingsProvider interface {
	CommerceSettings(ctx context.Context, projectID string) (CommerceSettings, error)
}

type CheckoutCountry struct {
	Code  string
	Label string
}

type CheckoutInput struct {
	Countries      []CheckoutCountry
	DefaultCountry string
}

var (
	productKey  = core.NewAttachmentKey[ProductDataSource]("builder.product")
	commerceKey = core.NewAttachmentKey[CommerceSettings]("builder.commerce")
	checkoutKey = core.NewAttachmentKey[CheckoutInput]("builder.checkout")
)

func SetProduct(ctx *core.RenderContext, ds ProductDataSource) {
	core.SetAttachment(ctx, productKey, ds)
}

func SetCommerce(ctx *core.RenderContext, s CommerceSettings) {
	core.SetAttachment(ctx, commerceKey, s)
}

func SetCheckoutCountries(ctx *core.RenderContext, countries []CheckoutCountry) {
	core.SetAttachment(ctx, checkoutKey, CheckoutInput{
		Countries:      countries,
		DefaultCountry: i18n.GetDefaultCountry(),
	})
}

func ProductOf(ctx *core.RenderContext) (ProductDataSource, bool) {
	return core.Attachment(ctx, productKey)
}

func CommerceOf(ctx *core.RenderContext) CommerceSettings {
	v, _ := core.Attachment(ctx, commerceKey)
	return v
}

func CheckoutOf(ctx *core.RenderContext) CheckoutInput {
	v, _ := core.Attachment(ctx, checkoutKey)
	return v
}

func SetCheckout(ctx *core.RenderContext, in CheckoutInput) {
	core.SetAttachment(ctx, checkoutKey, in)
}

// 选项 helper 供装配层与测试包构造 builder 编译选项（不依赖 builder 包）。
func ProductOption(ds ProductDataSource) func(*core.RenderContext) {
	return func(ctx *core.RenderContext) { SetProduct(ctx, ds) }
}

func CommerceOption(s CommerceSettings) func(*core.RenderContext) {
	return func(ctx *core.RenderContext) { SetCommerce(ctx, s) }
}

func CheckoutOption(countries []CheckoutCountry) func(*core.RenderContext) {
	return func(ctx *core.RenderContext) { SetCheckoutCountries(ctx, countries) }
}

func ProductFromContext(ctx *core.RenderContext) ProductDataSource {
	v, _ := ProductOf(ctx)
	return v
}

func CheckoutCountriesFromContext(ctx *core.RenderContext) []CheckoutCountry {
	return CheckoutOf(ctx).Countries
}
