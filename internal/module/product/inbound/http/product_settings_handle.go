package producthttp

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// ProductSettingsPageTemplate 是商品设置页。
const ProductSettingsPageTemplate = "admin/product/product_settings.html"

const productErrSceneSettings = "product"

// productSettingsHandle 渲染商品设置页与保存。
type productSettingsHandle struct {
	products productcontract.ProductService
	projects projectcontract.ProjectLister
}

// ProductSettingsForm 是商品设置页表单。
type ProductSettingsForm struct {
	ProjectID           string `form:"projectId"`
	WarnBelowCost       string `form:"warnBelowCost"`
	DefaultBundleLayout string `form:"defaultBundleLayout"`
}

// ProductSettingsPage 渲染商品设置页。
func (h *productSettingsHandle) ProductSettingsPage(c *gin.Context) {
	q, err := binding.ParseQuery[productdto.ProductSettingsQueryReq](c)
	if err != nil {
		pageview.FailParam(c, productErrSceneSettings)
		return
	}
	list, serr := h.projects.List(c.Request.Context())
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, productErrSceneSettings, serr)
		return
	}
	selected := projectcontract.PickSelected(q.Project, list)
	settings, gerr := h.products.GetProductSettings(c.Request.Context(), selected)
	if gerr != nil {
		pageview.FailScene(c, productErrSceneSettings, gerr)
		return
	}
	pageview.RenderPage(c, ProductSettingsPageTemplate, gin.H{
		"Projects": list, "SelectedProject": selected, "Settings": settings,
	})
}

// ProductSettingsSave 保存商品设置。
func (h *productSettingsHandle) ProductSettingsSave(c *gin.Context) {
	form, err := binding.ParseForm[ProductSettingsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrSceneSettings, productenums.Err(productenums.ErrInvalidParam))
		return
	}
	in := &productdto.ProductSettingsResp{
		WarnBelowCost:       form.WarnBelowCost == "1",
		DefaultBundleLayout: strings.TrimSpace(form.DefaultBundleLayout),
	}
	if serr := h.products.SaveProductSettings(c.Request.Context(), strings.TrimSpace(form.ProjectID), in,
		strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), builtin.OperatorName(c)); serr != nil {
		pageview.FailScene(c, productErrSceneSettings, serr)
		return
	}
	pageview.Success(c)
}
