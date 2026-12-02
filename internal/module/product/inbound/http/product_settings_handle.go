package producthttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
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
	products  productcontract.ProductService
	projects  projectcontract.ProjectLister
	templates contenttemplatecontract.ContentTemplateService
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
	data, derr := h.pageData(c.Request.Context(), q.Project)
	if derr != nil {
		pageview.FailScene(c, productErrSceneSettings, derr)
		return
	}
	pageview.RenderPage(c, ProductSettingsPageTemplate, data)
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

// FrontTemplateBinding 是「前端模板绑定」卡片的渲染数据。
type FrontTemplateBinding struct {
	DetailOptions  []*contenttemplatedto.TemplateResp
	ArchiveOptions []*contenttemplatedto.TemplateResp
	DetailDefault  *contenttemplatedto.TemplateResp
	ArchiveDefault *contenttemplatedto.TemplateResp
}

// buildFrontTemplateBinding 按角色拆分商品类模板并标出各自默认项。
func buildFrontTemplateBinding(list []*contenttemplatedto.TemplateResp) *FrontTemplateBinding {
	out := &FrontTemplateBinding{DetailOptions: []*contenttemplatedto.TemplateResp{}, ArchiveOptions: []*contenttemplatedto.TemplateResp{}}
	for _, tpl := range list {
		if tpl == nil {
			continue
		}
		switch tpl.TemplateRole {
		case contenttemplatecontract.TemplateRoleDetail:
			out.DetailOptions = append(out.DetailOptions, tpl)
			if tpl.IsDefault {
				out.DetailDefault = tpl
			}
		case contenttemplatecontract.TemplateRoleArchive:
			out.ArchiveOptions = append(out.ArchiveOptions, tpl)
			if tpl.IsDefault {
				out.ArchiveDefault = tpl
			}
		}
	}
	return out
}

// ProductTemplateBindForm 是「前端模板绑定」切换表单。
type ProductTemplateBindForm struct {
	ProjectID  string `form:"projectId"`
	Role       string `form:"role"`
	TemplateID string `form:"templateId" binding:"required"`
}

// ProductSettingsTemplateBind 设默认商品详情/列表模板并写设置审计。
func (h *productSettingsHandle) ProductSettingsTemplateBind(c *gin.Context) {
	form, err := binding.ParseForm[ProductTemplateBindForm](c)
	if err != nil || (form.Role != contenttemplatecontract.TemplateRoleDetail &&
		form.Role != contenttemplatecontract.TemplateRoleArchive) {
		pageview.FailStatus(c, http.StatusBadRequest, productErrSceneSettings, productenums.Err(productenums.ErrInvalidParam))
		return
	}
	if berr := h.bindTemplate(c.Request.Context(), form, builtin.CurrentUserID(c), builtin.OperatorName(c)); berr != nil {
		pageview.FailScene(c, productErrSceneSettings, berr)
		return
	}
	pageview.Success(c)
}

// pageData 组装商品设置页数据：工程选择、设置与前端模板绑定。
func (h *productSettingsHandle) pageData(ctx context.Context, rawProject string) (gin.H, error) {
	list, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(rawProject, list)
	settings, err := h.products.GetProductSettings(ctx, selected)
	if err != nil {
		return nil, err
	}
	binding := &FrontTemplateBinding{}
	if h.templates != nil {
		templates, lerr := h.templates.List(ctx, &contenttemplatedto.ListReq{
			ProjectID: selected, EntityType: productcontract.EntityTypeProduct,
		})
		if lerr != nil {
			return nil, lerr
		}
		binding = buildFrontTemplateBinding(templates)
	}
	return gin.H{"Projects": list, "SelectedProject": selected, "Settings": settings, "Binding": binding}, nil
}

// bindTemplate 设默认前端模板并写设置审计。
func (h *productSettingsHandle) bindTemplate(ctx context.Context, form *ProductTemplateBindForm,
	operatorID uint64, operatorName string) error {
	if h.templates == nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if _, err := h.templates.Activate(ctx, &contenttemplatedto.ActivateReq{ID: form.TemplateID}); err != nil {
		return err
	}
	return h.products.RecordSettingAudit(ctx, form.ProjectID, "template:"+form.Role,
		strconv.FormatInt(int64(operatorID), 10), operatorName)
}
