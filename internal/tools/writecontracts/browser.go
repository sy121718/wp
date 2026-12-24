package writecontracts

import (
	"context"
	"fmt"
	"go/ast"
	"reflect"
	"runtime"
	"strings"

	block "go_wp/internal/module/block/contract"
	inventory "go_wp/internal/module/inventory/contract"
	media "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	product "go_wp/internal/module/product/contract"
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
		endpoint("GET /api/inventory/transfer/stock-options", "query", inventory.TransferService.ListTransferStockOptions),
		{"GET /api/media/category/tree", "none", nil, reflect.TypeOf(media.MediaService.CategoryTree).Out(0), methodName(media.MediaService.CategoryTree)},
		endpoint("GET /api/media/list", "query", media.MediaService.List),
		endpoint("GET /api/product/category/parents", "query", product.ProductService.SearchCategoryParents),
		endpoint("GET /api/product/tag/products", "query", product.ProductService.ListTagProducts),
		endpoint("POST /api/block/clone", "json", block.BlockService.CloneAST),
		{"POST /api/media/upload", "multipart", reflect.TypeFor[mediadto.UploadReq](), reflect.TypeOf(media.MediaService.Upload).Out(0), methodName(media.MediaService.Upload)},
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
