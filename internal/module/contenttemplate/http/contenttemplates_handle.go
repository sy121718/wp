package contenttemplatehttp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const contentTemplatesListPath = "/admin/content-templates"

const (
	contentTemplateErrScene = "content_template"

	contentTemplateMissingIDText = "缺少模板 id"
)

var contentTemplateErrInternalFallback = pageview.InternalMsg().Fallback

type contentTemplateMsg = facing.Msg

// contentTemplateInternalMsg 是归口错误事实：取词归模板，Go 不生产成品句。
func contentTemplateInternalMsg() contentTemplateMsg {
	return pageview.InternalMsg()
}

func (h *Handle) sampleForList(ctx context.Context, projectID, entityType string) (string, facing.Msg) {
	id, hint, err := h.sampleEntityID(ctx, projectID, entityType)
	if err != nil {
		fact := pageview.PageErrorFactQuiet(nil, contentTemplateErrScene, err)
		return "", facing.Msg{Key: fact.Key, Fallback: fact.Fallback}
	}
	return id, hint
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

var contentTemplateImpactUnparsableMsg = facing.Msg{
	Key:      contenttemplateenums.ImpactUnparsable,
	Fallback: "有 %s 份文档无法解析，影响面可能不完整（这些文档仍可能引用本模板）。",
}

func (h *Handle) ContentTemplatesPage(c *web.Ctx) (any, error) {
	return h.contentTemplatesPage(c, false)
}

// MyContentTemplatesPage 渲染分配给我的内容模板。
func (h *Handle) MyContentTemplatesPage(c *web.Ctx) (any, error) {
	return h.contentTemplatesPage(c, true)
}

// ContentTemplateNewPage 渲染新建文章详情模板的独立页。
func (h *Handle) ContentTemplateNewPage(c *web.Ctx) (any, error) {
	req, err := binding.Query[contenttemplatedto.ContentTemplatesPageQueryReq](c)
	if err != nil {
		return nil, err
	}

	projectID := strings.TrimSpace(req.Project)
	if projectID == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}

	headers, footers, err := contenttemplateservice.StructurePresetGroups()
	if err != nil {
		return nil, err
	}
	return &contenttemplatedto.ContentTemplateFormPageResp{
		SelectedProject: projectID, EntityType: req.EntityType, HeaderPresets: headers, FooterPresets: footers,
	}, nil
}

func (h *Handle) contentTemplatesPage(c *web.Ctx, mineOnly bool) (*contenttemplatedto.ContentTemplatesPageResp, error) {
	ctx := c.Context()
	req, err := binding.Query[contenttemplatedto.ContentTemplatesPageQueryReq](c)
	if err != nil {
		return nil, err
	}
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	view := newContentTemplatesView(req, projects, mineOnly)
	if h.listReader == nil {
		return nil, fmt.Errorf("内容模板服务未装配")
	}

	var ids []string
	if mineOnly {
		var idsErr error
		ids, idsErr = h.myContentTemplateIDs(c)
		if idsErr != nil {
			return nil, idsErr
		}
	}
	list, err := contenttemplateservice.ListWithImpact(ctx, h.listReader, &contenttemplatedto.ListReq{
		EntityType: view.EntityType, ProjectID: view.SelectedProject, IDs: ids,
	}, view.Category, h.sampleForList)
	if err != nil {
		return nil, err
	}
	view.Templates = list.Templates
	view.TemplateCount = len(view.Templates)

	view.ImpactAvailable = list.Impact.Available
	view.ImpactNote = contentTemplateImpactNote(list.Impact, list.ImpactErr)

	return view, nil
}

// newContentTemplatesView 组装列表页共用的工程与筛选事实。
func newContentTemplatesView(req *contenttemplatedto.ContentTemplatesPageQueryReq, projects []projectcontract.ProjectResp, mineOnly bool) *contenttemplatedto.ContentTemplatesPageResp {
	selected := projectcontract.PickSelected(req.Project, projects)
	entityType := strings.TrimSpace(req.EntityType)
	category := strings.TrimSpace(req.Category)
	return &contenttemplatedto.ContentTemplatesPageResp{
		Title: "MsgContentTpls", Projects: projects, SelectedProject: selected,
		EntityType: entityType,
		Category:   category,

		MineOnly: mineOnly,
		BasePath: contentTemplateListPath(mineOnly),
	}
}

func (h *Handle) ContentTemplateEditPage(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[contenttemplatedto.ContentTemplateEditPageQueryReq](c)
	if err != nil {
		return nil, err
	}
	templateID := strings.TrimSpace(req.ID)
	if templateID == "" {
		return nil, facing.NewMessage(contenttemplateenums.ErrInvalidParam, contentTemplateMissingIDText)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		projectID = strings.TrimSpace(req.Project)
	}
	tpl, err := h.get(c.Context(), &contenttemplatedto.GetReq{ID: templateID, ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	if tpl == nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
	}
	entityID := strings.TrimSpace(req.EntityID)
	if contenttemplatecontract.IsEntitylessTemplate(tpl.EntityType, tpl.TemplateRole) {
		entityID = ""
	} else if entityID == "" {
		sampleID, hint, serr := h.sampleEntityID(c.Context(), tpl.ProjectID, tpl.EntityType)
		if serr != nil {
			return nil, serr
		}
		if hint.Key != "" {
			return nil, facing.NewMessage(hint.Key, hint.Fallback)
		}
		entityID = sampleID
	}
	return web.Redirect(http.StatusFound, workbenchTemplateURL(tpl.ID, tpl.EntityType, entityID, tpl.ProjectID)), nil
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
func (h *Handle) sampleEntityID(ctx context.Context, projectID, entityType string) (id string, hint facing.Msg, err error) {
	switch entityType {
	case "product":
		if h.sampleProductID == nil {
			return "", contentTemplateHintProductNoMod, nil
		}
		sampleID, lerr := h.sampleProductID(ctx, projectID)
		if lerr != nil {
			return "", facing.Msg{}, lerr
		}
		sampleID = strings.TrimSpace(sampleID)
		if sampleID == "" {
			return "", contentTemplateHintNoProduct, nil
		}
		return sampleID, facing.Msg{}, nil
	case "article":
		if h.sampleArticleID == nil {
			return "", contentTemplateHintContentNoMod, nil
		}
		sampleID, lerr := h.sampleArticleID(ctx, projectID)
		if lerr != nil {
			return "", facing.Msg{}, lerr
		}
		sampleID = strings.TrimSpace(sampleID)
		if sampleID == "" {
			return "", contentTemplateHintNoArticle, nil
		}
		return sampleID, facing.Msg{}, nil
	default:
		return "", contentTemplateHintEntityTypeMiss, nil
	}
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
