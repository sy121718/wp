package producthttp

import (
	"errors"
	"net/http"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

const ProductTranslationsPageTemplate = "admin/product/product_translations.html"

type ProductTranslationInstancePort = productservice.ProductTranslationInstancePort

// ProductTranslationHandle 只做出入口：译文相关的跨模块端口由应用启动层在构造
// 商品 service 之后直接注入，句柄不再做运行期断言接线。
type ProductTranslationHandle struct {
	products productcontract.ProductService
}

func NewProductTranslationHandle(products productcontract.ProductService) *ProductTranslationHandle {
	return &ProductTranslationHandle{products: products}
}

func (h *ProductTranslationHandle) translationsReader() (productcontract.ProductTranslationsReader, error) {
	reader, ok := h.products.(productcontract.ProductTranslationsReader)
	if !ok {
		return nil, errors.New("商品译文工作台读模型未注入（装配缺陷）")
	}
	return reader, nil
}

func (h *ProductTranslationHandle) ProductTranslations(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductTranslationsPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	view, err := h.page(c, req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductTranslationsPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Translations", view)))
}

func (h *ProductTranslationHandle) SaveProductTranslations(c *gin.Context) {
	req, ok := productWrite.BindForm[productdto.SaveProductTranslationsReq](c)
	if !ok {
		return
	}
	view, err := h.save(c, req)
	if err != nil || !view.Saved {
		replySaveRejected(c, view, err)
		return
	}
	pageview.Success(c)
}

func replySaveRejected(c *gin.Context, view *productcontract.TranslationSaveResult, err error) {
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	// 行级错误是业务事实：结构化交给 Jet 片段取词，不走 JSON 出口。
	c.Header("Cache-Control", "no-store")
	// 这是**失败**片段：状态码必须是 4xx，否则写基座会把拒绝当成成功。
	// 片段也走路由上已装的渲染器：取词与请求事实由它统一注入。
	pageview.RenderFragmentStatus(c, http.StatusBadRequest, "admin/product/components/translation_save_errors.html", pageview.Objects(
		pageview.Object("Title", productservice.TranslationsErrorsTitle()),
		pageview.Object("Rows", view.Errors),
	))
}

func (h *ProductTranslationHandle) page(c *gin.Context, req *productdto.ProductTranslationsPageReq) (*productcontract.ProductTranslations, error) {
	reader, err := h.translationsReader()
	if err != nil {
		return nil, err
	}
	return reader.QueryProductTranslations(c.Request.Context(), req)
}

func (h *ProductTranslationHandle) save(c *gin.Context, req *productdto.SaveProductTranslationsReq) (*productcontract.TranslationSaveResult, error) {
	reader, err := h.translationsReader()
	if err != nil {
		return nil, err
	}
	return reader.SaveProductTranslations(c.Request.Context(), req)
}
