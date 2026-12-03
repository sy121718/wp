package contenttemplatehttp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
)

const contentTemplatesListPath = "/admin/content-templates"

const contentTemplatesNotReadyText = "内容模板能力未装配，无法删除。"

// ContentTemplatesPageTemplate 是内容模板管理整页模板。
const ContentTemplatesPageTemplate = "admin/contenttemplate/content_templates.html"

// ContentTemplateNewPageTemplate 是新建文章详情模板的独立页模板。
const ContentTemplateNewPageTemplate = "admin/contenttemplate/content_template_new.html"

const (
	contentTemplateErrScene = "content_template"

	contentTemplateMissingIDText     = "缺少模板 id"
	contentTemplateNotFoundText      = "模板不存在"
	contentTemplateSampleMissingText = "缺少预览样例实体"

	contentTemplateActivateDoneText = "已切换生效模板，引用它的页面与实例会重新构建。"
)

var contentTemplateErrInternalFallback = pageview.InternalMsg().Fallback

type contentTemplateMsg = facing.Msg

// contentTemplateInternalMsg 是归口错误事实：取词归模板，Go 不生产成品句。
func contentTemplateInternalMsg() contentTemplateMsg {
	return pageview.InternalMsg()
}

// sampleErrMsg 把样例实体选取失败折成错误事实：
// 有原因事实就用它；否则用错误事实（内部错误已归口，不透出原文）。
func sampleErrMsg(_ *gin.Context, hint facing.Msg, err error) contentTemplateMsg {
	if !hint.Empty() {
		return hint
	}
	if err == nil {
		return contentTemplateMsg{}
	}
	fact := pageview.PageErrorFactQuiet(nil, contentTemplateErrScene, err)
	return contentTemplateMsg{Key: fact.Key, Fallback: fact.Fallback}
}

var (
	contentTemplateHintProductNoMod = facing.Msg{
		Key: contenttemplateenums.HintProductNoMod, Fallback: "商品模块未装配，无法自动选取预览样例",
	}
	contentTemplateHintContentNoMod = facing.Msg{
		Key: contenttemplateenums.HintContentNoMod, Fallback: "内容模块未装配，无法自动选取预览样例",
	}
	contentTemplateHintNoProduct = facing.Msg{
		Key: contenttemplateenums.HintNoProduct, Fallback: "工程内还没有商品，无法预览商品详情模板",
	}
	contentTemplateHintNoArticle = facing.Msg{
		Key: contenttemplateenums.HintNoArticle, Fallback: "工程内还没有文章，无法预览文章详情模板",
	}
	contentTemplateHintEntityTypeMiss = facing.Msg{
		Key: contenttemplateenums.HintEntityTypeMiss, Fallback: "暂不支持该实体类型的预览样例自动选取（本页只支持商品与文章）",
	}
)

var contentTemplateImpactUnavailableMsg = facing.Msg{
	Key:      contenttemplateenums.ImpactUnavailable,
	Fallback: "引用反查能力未装配：本页无法列出引用这套模板的页面与实例，删除前请人工确认。",
}

var (
	contentTemplateMissingIDMsg     = contentTemplateMsg{Fallback: contentTemplateMissingIDText}
	contentTemplateNotFoundMsg      = contentTemplateMsg{Fallback: contentTemplateNotFoundText}
	contentTemplateSampleMissingMsg = contentTemplateMsg{Fallback: contentTemplateSampleMissingText}
)

var contentTemplateImpactUnparsableMsg = facing.Msg{
	Key:      contenttemplateenums.ImpactUnparsable,
	Fallback: "有 %s 份文档无法解析，影响面可能不完整（这些文档仍可能引用本模板）。",
}

func contentTemplateJump(c *gin.Context, ok bool, msg contentTemplateMsg) {
	// 回跳由发起页面声明；这里只交结果事实。
	if ok {
		pageview.SuccessWith(c, pageview.SuccessFact{Key: msg.Key, Fallback: msg.Fallback, Args: msg.Args})
		return
	}
	pageview.FailMessage(c, contentTemplateErrScene, msg.Key, msg.Fallback, msg.Args...)
}

type contentTemplatePageHandle struct {
	templates contenttemplatecontract.ContentTemplateService
	projects  projectcontract.ProjectLister
	products  productcontract.ProductService
	contents  contentcontract.ContentService

	assignments *assignment.Store
	assignables assignment.Directory
}

func newContentTemplatePageHandle(templates contenttemplatecontract.ContentTemplateService,
	projects projectcontract.ProjectLister, products productcontract.ProductService,
	contents contentcontract.ContentService) *contentTemplatePageHandle {
	return &contentTemplatePageHandle{
		templates: templates, projects: projects, products: products, contents: contents,
	}
}

type ContentTemplatePageHandle = contentTemplatePageHandle

func NewContentTemplatePageHandle(templates contenttemplatecontract.ContentTemplateService,
	projects projectcontract.ProjectLister, products productcontract.ProductService,
	contents contentcontract.ContentService) *ContentTemplatePageHandle {
	return newContentTemplatePageHandle(templates, projects, products, contents)
}

func (h *contentTemplatePageHandle) ContentTemplatesPage(c *gin.Context) {
	h.contentTemplatesPage(c, false)
}

// MyContentTemplatesPage 渲染分配给我的内容模板。
func (h *contentTemplatePageHandle) MyContentTemplatesPage(c *gin.Context) {
	h.contentTemplatesPage(c, true)
}

// ContentTemplateNewPage 渲染新建文章详情模板的独立页。
func (h *contentTemplatePageHandle) ContentTemplateNewPage(c *gin.Context) {
	req, err := binding.ParseQuery[contenttemplatedto.ContentTemplatesPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, contentTemplateErrScene)
		return
	}
	projectID := strings.TrimSpace(req.Project)
	if projectID == "" {
		c.Redirect(http.StatusFound, contentTemplatesListPath)
		return
	}
	pageview.RenderPage(c, ContentTemplateNewPageTemplate, &contenttemplatedto.ContentTemplateFormPageResp{
		SelectedProject: projectID,
		CancelHref:      contentTemplatesListPath + "?project=" + url.QueryEscape(projectID),
	})
}

func (h *contentTemplatePageHandle) contentTemplatesPage(c *gin.Context, mineOnly bool) {
	ctx := c.Request.Context()
	req, err := binding.ParseQuery[contenttemplatedto.ContentTemplatesPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	projects, err := h.projects.List(ctx)
	if err != nil {

		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	view := newContentTemplatesView(req, projects, mineOnly)
	if h.templates == nil {

		view.Ready = false
		pageview.RenderPage(c, ContentTemplatesPageTemplate, view)
		return
	}

	impact, impactErr := h.templates.Impact(ctx, &contenttemplatedto.ImpactReq{ProjectID: view.SelectedProject})
	if impactErr != nil || impact == nil {
		impact = &contenttemplatedto.ImpactResp{Available: false}
	}
	var ids []string
	if mineOnly {
		var idsErr error
		ids, idsErr = h.myContentTemplateIDs(c)
		if idsErr != nil {
			view.Err = sampleErrMsg(c, facing.Msg{}, idsErr)
			ids = []string{}
		}
	}
	list, err := h.templates.List(ctx, &contenttemplatedto.ListReq{EntityType: view.EntityType, ProjectID: view.SelectedProject, IDs: ids})
	if err != nil {

		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	list = filterTemplatesByCategory(list, view.Category)

	view.Templates = h.templateRows(c, list, contentTemplateRefsByTemplate(c, impact), view.SelectedProject)
	view.TemplateCount = len(view.Templates)
	view.Ready = true

	view.ImpactAvailable = impact.Available
	view.ImpactNote = contentTemplateImpactNote(impact, impactErr)

	pageview.RenderPage(c, ContentTemplatesPageTemplate, view)
}

// newContentTemplatesView 组装列表页共用的工程与筛选事实。
func newContentTemplatesView(req *contenttemplatedto.ContentTemplatesPageQueryReq, projects []projectcontract.ProjectResp, mineOnly bool) *contenttemplatedto.ContentTemplatesPageResp {
	selected := projectcontract.PickSelected(req.Project, projects)
	entityType := strings.TrimSpace(req.EntityType)
	category := strings.TrimSpace(req.Category)
	return &contenttemplatedto.ContentTemplatesPageResp{
		Title: "MsgContentTemplatesTitle", Projects: projects, SelectedProject: selected,
		EntityType: entityType,
		Category:   category,

		Err:      facing.Msg{},
		Ready:    true,
		MineOnly: mineOnly,
		BasePath: contentTemplateListPath(mineOnly),
	}
}

// templateRows 把模板实体与引用面折成列表行：逐行映射归控制器，
// 但取词只交事实（LabelPair / Msg），成品句由模板按请求语言生成。
func (h *contentTemplatePageHandle) templateRows(c *gin.Context,
	list []*contenttemplatedto.TemplateResp,
	refsByTemplate map[string]*contenttemplatedto.ContentTemplateImpactRow, projectID string) []contenttemplatedto.TemplateListRowResp {
	rows := make([]contenttemplatedto.TemplateListRowResp, 0, len(list))
	for _, t := range list {
		isStructure := contenttemplatemodel.IsStructureTemplateType(t.EntityType)
		isEntityless := contenttemplatecontract.IsEntitylessTemplate(t.EntityType, t.TemplateRole)
		editURL := ""
		var sampleNote facing.Msg
		if isEntityless {
			editURL = workbenchTemplateURL(t.ID, t.EntityType, "", projectID)
		} else {
			sampleID, sampleHint, sampleErr := h.sampleEntityID(c.Request.Context(), projectID, t.EntityType)
			if sampleErr == nil && strings.TrimSpace(sampleHint.Key) == "" && sampleID != "" {
				editURL = workbenchTemplateURL(t.ID, t.EntityType, sampleID, projectID)
			}
			sampleNote = sampleErrMsg(c, sampleHint, sampleErr)
		}
		refs := refsByTemplate[t.ID]
		if refs == nil {
			refs = &contenttemplatedto.ContentTemplateImpactRow{Pages: []contenttemplatedto.ContentTemplatePageRef{}, Instances: []contenttemplatedto.ContentTemplateInstanceRef{}}
		}
		cond := contenttemplatecontract.ParseTemplateConditions(t.Conditions)
		rows = append(rows, contenttemplatedto.TemplateListRowResp{
			ID: t.ID, Name: t.Name, EntityType: t.EntityType,
			TemplateRole: t.TemplateRole,
			DraftVersion: t.DraftVersion, UpdatedAt: t.UpdatedAt,

			IsStructure: isStructure,
			Type:        contenttemplateenums.EntityTypeLabel(t.EntityType),
			Role:        contenttemplateenums.TemplateRoleLabel(t.TemplateRole),
			IsDefault:   t.IsDefault,

			Priority:          t.Priority,
			HasConditions:     !cond.IsEmpty(),
			ConditionsSummary: formatTemplateConditionsSummary(cond),
			CategoryIDsRaw:    strings.Join(cond.CategoryIDs, ", "),
			BrandIDsRaw:       strings.Join(cond.BrandIDs, ", "),
			TagsRaw:           strings.Join(cond.Tags, ", "),

			EditURL: editURL, SampleNote: sampleNote,

			RefPages:         toTemplatePageRefs(refs.Pages),
			RefInstances:     toTemplateInstanceRefs(refs.Instances),
			RefCount:         refs.Count,
			RefPageCount:     len(refs.Pages),
			RefInstanceCount: len(refs.Instances),
		})
	}
	return rows
}

func (h *contentTemplatePageHandle) ContentTemplateEditPage(c *gin.Context) {
	req, err := binding.ParseQuery[contenttemplatedto.ContentTemplateEditPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	templateID := strings.TrimSpace(req.ID)
	if templateID == "" {
		contentTemplateJump(c, false, contentTemplateMissingIDMsg)
		return
	}
	entityID := strings.TrimSpace(req.EntityID)
	entityType := strings.TrimSpace(req.EntityType)
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		projectID = strings.TrimSpace(req.Project)
	}
	if h.templates != nil {
		tpl, err := h.templates.Get(c.Request.Context(), &contenttemplatedto.GetReq{ID: templateID})
		if err != nil {
			contentTemplateJump(c, false, contentTemplateNotFoundMsg)
			return
		}
		if contenttemplatecontract.IsEntitylessTemplate(tpl.EntityType, tpl.TemplateRole) {
			c.Redirect(http.StatusFound, workbenchTemplateURL(templateID, tpl.EntityType, "", projectID))
			return
		}
		if entityType == "" {
			entityType = tpl.EntityType
		}
		if entityID == "" {
			sampleID, hint, serr := h.sampleEntityID(c.Request.Context(), projectID, entityType)
			if serr != nil || strings.TrimSpace(hint.Key) != "" {
				contentTemplateJump(c, false, sampleErrMsg(c, hint, serr))
				return
			}
			entityID = sampleID
		}
	}
	if entityID == "" || entityType == "" {
		contentTemplateJump(c, false, contentTemplateSampleMissingMsg)
		return
	}
	c.Redirect(http.StatusFound, workbenchTemplateURL(templateID, entityType, entityID, projectID))
}

func workbenchTemplateURL(templateID, entityType, entityID, projectID string) string {
	q := url.Values{}
	q.Set("template", templateID)
	if entityType != "" {
		q.Set("entityType", entityType)
	}
	if entityID != "" {
		q.Set("entityId", entityID)
	}
	if projectID != "" {
		q.Set("projectId", projectID)
	}
	return "/workbench?" + q.Encode()
}

// sampleEntityID 返回可用于预览的样例实体；取不到时给出**原因事实**（key + 兜底），
// 不在这里拼成品句 —— 页面与回跳提示都由各自的取词出口处理。
func (h *contentTemplatePageHandle) sampleEntityID(ctx context.Context, projectID, entityType string) (id string, hint facing.Msg, err error) {
	switch entityType {
	case "product":
		if h.products == nil {
			return "", contentTemplateHintProductNoMod, nil
		}
		list, lerr := h.products.List(ctx, &productdto.ListReq{ProjectID: projectID, Page: 1, Size: 1})
		if lerr != nil {
			return "", facing.Msg{}, lerr
		}
		if len(list) == 0 {
			return "", contentTemplateHintNoProduct, nil
		}
		return list[0].ID, facing.Msg{}, nil
	case "article":
		if h.contents == nil {
			return "", contentTemplateHintContentNoMod, nil
		}
		list, lerr := h.contents.List(ctx, &contentdto.ListReq{EntityType: "article", Limit: 1})
		if lerr != nil {
			return "", facing.Msg{}, lerr
		}
		if len(list) == 0 {
			return "", contentTemplateHintNoArticle, nil
		}
		return list[0].ID, facing.Msg{}, nil
	default:
		return "", contentTemplateHintEntityTypeMiss, nil
	}
}

func contentTemplateRefsByTemplate(c *gin.Context, impact *contenttemplatedto.ImpactResp) map[string]*contenttemplatedto.ContentTemplateImpactRow {
	out := map[string]*contenttemplatedto.ContentTemplateImpactRow{}
	if impact == nil {
		return out
	}
	for _, ref := range impact.References {
		row := out[ref.TemplateID]
		if row == nil {
			row = &contenttemplatedto.ContentTemplateImpactRow{Pages: []contenttemplatedto.ContentTemplatePageRef{}, Instances: []contenttemplatedto.ContentTemplateInstanceRef{}}
			out[ref.TemplateID] = row
		}
		slots := contentTemplateSlotsLabel(ref.Slots)
		switch ref.Kind {
		case contenttemplatedto.ReferenceKindPage:
			label := strings.TrimSpace(ref.PageTitle)
			if label == "" {
				label = strings.TrimSpace(ref.PagePath)
			}
			if label == "" {
				label = ref.PageID
			}
			row.Pages = append(row.Pages, contenttemplatedto.ContentTemplatePageRef{
				Label: label, Path: strings.TrimSpace(ref.PagePath), Slots: slots,

				URL: "/workbench?id=" + url.QueryEscape(ref.PageID),
			})
		case contenttemplatedto.ReferenceKindInstance:
			label := strings.TrimSpace(ref.URLPath)
			if label == "" {
				label = strings.TrimSpace(ref.EntityType + " " + ref.EntityID)
			}
			row.Instances = append(row.Instances, contenttemplatedto.ContentTemplateInstanceRef{
				Label: label, Entity: strings.TrimSpace(ref.EntityType + " " + ref.EntityID),
				Path: strings.TrimSpace(ref.URLPath), Slots: slots,
			})
		}
	}
	for _, row := range out {
		row.Count = len(row.Pages) + len(row.Instances)
	}
	return out
}

// contentTemplateSlotsLabel 把槽位名折成 LabelPair 列表：取词归模板，
// 控制器只交「这是哪个槽位」的事实。未知槽位用原值作兜底。
func contentTemplateSlotsLabel(slots []string) []contenttemplateenums.LabelPair {
	if len(slots) == 0 {
		return nil
	}
	out := make([]contenttemplateenums.LabelPair, 0, len(slots))
	for _, slot := range slots {
		switch slot {
		case builder.SlotHeader:
			out = append(out, contenttemplateenums.LabelSlotHeader)
		case builder.SlotFooter:
			out = append(out, contenttemplateenums.LabelSlotFooter)
		case "announcement":
			out = append(out, contenttemplateenums.LabelSlotAnnouncement)
		case "popup":
			out = append(out, contenttemplateenums.LabelSlotPopup)
		default:
			out = append(out, contenttemplateenums.LabelPair{Fallback: slot})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Fallback < out[j].Fallback })
	return out
}

func filterTemplatesByCategory(list []*contenttemplatedto.TemplateResp, category string) []*contenttemplatedto.TemplateResp {
	cat := strings.TrimSpace(category)
	if cat == "" || cat == "all" {
		return list
	}
	out := make([]*contenttemplatedto.TemplateResp, 0, len(list))
	for _, item := range list {
		if item == nil {
			continue
		}
		switch cat {
		case "structure":
			if contenttemplatemodel.IsStructureTemplateType(item.EntityType) {
				out = append(out, item)
			}
		case "product":
			if item.EntityType == "product" || item.EntityType == "category" || item.EntityType == "brand" {
				out = append(out, item)
			}
		case "article":
			if item.EntityType == "article" || item.EntityType == "tag" {
				out = append(out, item)
			}
		case "commerce":
			if item.EntityType == contenttemplatemodel.EntityTypeCommerce || item.EntityType == contenttemplatemodel.EntityTypeSystem {
				out = append(out, item)
			}
		default:
			out = append(out, item)
		}
	}
	return out
}

func formatTemplateConditionsSummary(cond contenttemplatecontract.TemplateConditions) string {
	if cond.IsEmpty() {
		return ""
	}
	parts := make([]string, 0, 3)
	if len(cond.CategoryIDs) > 0 {
		parts = append(parts, fmt.Sprintf("分类(%d)", len(cond.CategoryIDs)))
	}
	if len(cond.BrandIDs) > 0 {
		parts = append(parts, fmt.Sprintf("品牌(%d)", len(cond.BrandIDs)))
	}
	if len(cond.Tags) > 0 {
		parts = append(parts, fmt.Sprintf("标签(%d)", len(cond.Tags)))
	}
	return strings.Join(parts, " · ")
}

// contentTemplateImpactNote 返回引用面提示的**事实**（key + 兜底 + 参数）；
// 取词归模板，Go 不拼成品句。
func contentTemplateImpactNote(impact *contenttemplatedto.ImpactResp, err error) contentTemplateMsg {
	if err != nil {
		return contentTemplateInternalMsg()
	}
	if impact == nil || !impact.Available {
		return contentTemplateImpactUnavailableMsg
	}
	if impact.Unparsable > 0 {
		msg := contentTemplateImpactUnparsableMsg
		msg.Args = []string{fmt.Sprint(impact.Unparsable)}
		return msg
	}
	return contentTemplateMsg{}
}

func toTemplatePageRefs(in []contenttemplatedto.ContentTemplatePageRef) []contenttemplatedto.TemplatePageRefResp {
	out := make([]contenttemplatedto.TemplatePageRefResp, 0, len(in))
	for _, r := range in {
		out = append(out, contenttemplatedto.TemplatePageRefResp{
			Label: r.Label, Path: r.Path, Slots: r.Slots, URL: r.URL,
		})
	}
	return out
}

func toTemplateInstanceRefs(in []contenttemplatedto.ContentTemplateInstanceRef) []contenttemplatedto.TemplateInstanceRefResp {
	out := make([]contenttemplatedto.TemplateInstanceRefResp, 0, len(in))
	for _, r := range in {
		out = append(out, contenttemplatedto.TemplateInstanceRefResp{
			Label: r.Label, Entity: r.Entity, Path: r.Path, Slots: r.Slots,
		})
	}
	return out
}
