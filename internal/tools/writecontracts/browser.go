package writecontracts

import (
	"context"
	"fmt"
	"go/ast"
	"reflect"
	"runtime"
	"strings"

	block "go_wp/internal/module/block/contract"
	contentdto "go_wp/internal/module/content/dto"
	inventory "go_wp/internal/module/inventory/contract"
	media "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	mediahttp "go_wp/internal/module/media/inbound/http"
	navigation "go_wp/internal/module/navigation/contract"
	page "go_wp/internal/module/page/contract"
	payment "go_wp/internal/module/payment/service"
	presentation "go_wp/internal/module/presentation/contract"
	product "go_wp/internal/module/product/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchrender "go_wp/internal/module/workbench/render"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/builder/core"
)

// BrowserEndpoint 只关联浏览器实际调用的结构化端点，普通 Jet 表单不生成客户端声明。
type BrowserEndpoint struct {
	Key           string
	Encoding      string
	Input, Output reflect.Type
	serviceMethod string
}

// 请求与返回类型直接取自控制器调用的契约方法，不复制 DTO 字段。
func endpoint[S, I, O any](key, encoding string, method func(S, context.Context, *I) (O, error)) BrowserEndpoint {
	return BrowserEndpoint{key, encoding, reflect.TypeFor[I](), reflect.TypeFor[O](), methodName(method)}
}

func methodName(method any) string {
	name := runtime.FuncForPC(reflect.ValueOf(method).Pointer()).Name()
	return name[strings.LastIndexByte(name, '.')+1:]
}

// BrowserEndpoints 的排序同时决定声明顺序和审计顺序。上传在绑定后拆分参数，显式关联其表单 DTO。
func BrowserEndpoints() []BrowserEndpoint {
	return []BrowserEndpoint{
		{"GET /api/content/collections", "none", nil, reflect.TypeFor[contentdto.CollectionSchemasResp](), methodName(core.CollectionSchemaProvider.CollectionSchemas)},
		endpoint("GET /api/inventory/transfer/stock-options", "query", inventory.TransferService.ListTransferStockOptions),
		{"GET /api/media/category/tree", "none", nil, reflect.TypeOf(media.MediaService.CategoryTree).Out(0), methodName(media.MediaService.CategoryTree)},
		endpoint("GET /api/media/list", "query", media.MediaService.List),
		endpoint("GET /api/page/detail", "query", page.PageService.Detail),
		endpoint("GET /api/page/list", "query", page.PageService.List),
		endpoint("GET /api/presentation/get", "query", presentation.PresentationService.Get),
		endpoint("GET /api/presentation/list", "query", presentation.PresentationService.List),
		endpoint("GET /api/product/category/parents", "query", product.ProductService.SearchCategoryParents),
		endpoint("GET /api/product/tag/products", "query", product.ProductService.ListTagProducts),
		{"GET /api/site/checkout/payment-methods", "query", reflect.TypeOf((*payment.Service).CheckoutChannels).In(2).Elem(), reflect.TypeOf((*payment.Service).CheckoutChannels).Out(0), methodName((*payment.Service).CheckoutChannels)},
		endpoint("GET /api/site/product/catalog", "query", product.PublicCatalogReader.PublicCatalog),
		endpoint("GET /api/site/product/options", "query", product.PublicProductOptionsReader.PublicProductOptions),
		endpoint("POST /api/block/clone", "json", block.BlockService.CloneAST),
		{"POST " + mediahttp.UploadPath, "multipart", reflect.TypeFor[mediadto.UploadReq](), reflect.TypeOf(media.MediaService.Upload).Out(0), methodName(media.MediaService.Upload)},
		{"POST /workbench/article-search", "json", reflect.TypeFor[workbenchdto.ArticleSearchReq](), reflect.TypeFor[[]workbenchdto.ArticleSearchItem](), methodName((*workbenchservice.Service).ArticleSearchItems)},
		{"POST /workbench/navigation/create", "form", reflect.TypeFor[workbenchdto.NavigationCreateReq](), reflect.TypeFor[workbenchdto.NavigationCreateResp](), methodName(navigation.Picker.Create)},
		{"POST /workbench/preview/node", "json", reflect.TypeFor[workbenchdto.NodePreviewReq](), reflect.TypeFor[*workbenchdto.NodePreviewResp](), methodName(workbenchrender.CompileNodePreview)},
		{"POST /workbench/product-search", "json", reflect.TypeFor[workbenchdto.ProductSearchReq](), reflect.TypeFor[[]workbenchdto.ProductSearchItem](), methodName((*workbenchservice.Service).ProductSearchItems)},
	}
}

type auditRoute struct{ handler, protocol string }

// checkBrowserEndpoints 与写端点检查共享同一次路由装配、同一批处理器及绑定索引。
func checkBrowserEndpoints(endpoints []BrowserEndpoint, routes map[string]auditRoute, index sourceIndex) error {
	for _, ep := range endpoints {
		route, ok := routes[ep.Key]
		if !ok || route.protocol != "json" || route.handler == "" {
			return fmt.Errorf("%s 未找到真实 JSON 路由（协议 %q）", ep.Key, route.protocol)
		}
		id := handlerIdentity(route.handler)
		src := index.funcs[id]
		if src == nil {
			return fmt.Errorf("%s 处理器 %s 缺失", ep.Key, id)
		}
		binding := bindingForIdentity(id, index)
		if ep.Input != nil {
			dto := ep.Input.PkgPath() + "." + ep.Input.Name()
			if binding.DTO != dto || binding.Protocol != ep.Encoding || binding.Reason != "" {
				return fmt.Errorf("%s 声明 %s %s，实际绑定 %+v", ep.Key, ep.Encoding, dto, binding)
			}
		} else if binding.DTO != "" || binding.Reason != "" {
			return fmt.Errorf("%s 声明无输入，实际绑定 %+v", ep.Key, binding)
		}
		called := false
		ast.Inspect(src.body, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.FuncLit:
				return false
			case *ast.CallExpr:
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == ep.serviceMethod {
					called = true
				}
			}
			return !called
		})
		if !called {
			return fmt.Errorf("%s 处理器 %s 未调用契约方法 %s", ep.Key, id, ep.serviceMethod)
		}
	}
	return nil
}
