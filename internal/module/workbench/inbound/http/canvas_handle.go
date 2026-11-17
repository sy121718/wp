package workbenchhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/builder/extensions/presets"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/safepath"
	"go_wp/pkg/upload"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
)

// CanvasLayoutTemplate 是工作台编辑器画布布局模板。
const CanvasLayoutTemplate = "workbench/layout"

// CanvasPageResp 是画布布局模板的渲染数据：页面、块、模板与实例四种模式共用。
type CanvasPageResp struct {
	Title      string `view:"title"`
	PageID     string `view:"pageId"`
	IsBlock    bool   `view:"isBlock"`
	IsTemplate bool   `view:"isTemplate"`

	IsStructureTemplate bool   `view:"isStructureTemplate"`
	DraftPath           string `view:"draftPath"`
	Version             int64  `view:"version"`

	Document string `view:"document"`
	Meta     string `view:"meta"`
	Schemas  string `view:"schemas"`

	JSVer string `view:"jsVer"`

	PreviewQS string `view:"previewQS"`

	// PreviewURL 是画布 iframe 的初始地址：页面/块/结构模板/实例四种模式由应用决定，
	// 工具布局只消费这个事实。
	PreviewURL string `view:"previewURL"`

	InstanceMode    bool   `view:"instanceMode"`
	RenderMode      string `view:"renderMode"`
	RenderModeLabel string `view:"renderModeLabel"`
}

// Workbench 渲染工作台编辑器页面：按查询参数分流页面、全局块、模板与实例。
func (h *Handle) Workbench(c *gin.Context) {
	req, err := binding.ParseQuery[workbenchdto.EditorQueryReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if blockID := strings.TrimSpace(req.Block); blockID != "" {
		h.workbenchBlock(c, blockID, req.ReturnURL)
		return
	}
	if templateID := strings.TrimSpace(req.Template); templateID != "" {
		h.workbenchTemplate(c, templateID, req.EntityType, req.EntityID, req.ProjectID)
		return
	}
	if instanceID := strings.TrimSpace(req.Instance); instanceID != "" {
		h.workbenchInstance(c, instanceID, req.ProjectID)
		return
	}
	pageID := strings.TrimSpace(req.ID)
	if pageID == "" {
		response.ErrorWithMessage(c, http.StatusBadRequest, workbenchenums.ErrMissingPageID)
		return
	}

	page, err := h.svc.PageByID(c.Request.Context(), pageID)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusNotFound, workbenchenums.ErrPageNotFound)
		return
	}
	documentJSON, err := json.Marshal(page.DraftDocument)
	if err != nil {

		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).Error(err, "草稿文档序列化失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrDraftEncodeFailed)
		return
	}

	metaJSON, err := json.Marshal(gin.H{

		"mediaBaseUrl":     upload.BaseURL(),
		"businessPresets":  presets.BusinessPresets(),
		"componentActions": builder.ComponentActions(),
		"target":           workbenchTargetOf(EditTargetPage),
		"pageId":           page.ID,
		"projectId":        page.ProjectID,
		"draftPath":        page.DraftPath,
		"version":          page.DraftVersion,

		"blocks": h.svc.BlockSummaries(c.Request.Context(), page.ProjectID),

		"themeId":       workbenchservice.ThemeIDOf(page),
		"themeSettings": h.svc.ThemeSettingsOf(c.Request.Context(), page),
	})
	if err != nil {

		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).Error(err, "工作台编辑器元数据序列化失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrEditorMetaEncodeFailed)
		return
	}

	schemas, err := componentsForCanvas()
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).Error(err, "组件 schema 生成失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrComponentSchemaBuildFailed)
		return
	}
	schemasJSON, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).Error(err, "组件 schema 序列化失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrComponentSchemaEncodeFailed)
		return
	}
	pageview.RenderPage(c, CanvasLayoutTemplate, &CanvasPageResp{
		Title:      workbenchservice.WorkbenchTitle(page, workbenchTrFunc(c)),
		PageID:     page.ID,
		IsBlock:    false,
		DraftPath:  page.DraftPath,
		Version:    page.DraftVersion,
		Document:   utils.JsonSafe(string(documentJSON)),
		Meta:       utils.JsonSafe(string(metaJSON)),
		Schemas:    utils.JsonSafe(string(schemasJSON)),
		JSVer:      workbenchservice.StaticJSVersion(),
		PreviewURL: "/workbench/preview?id=" + page.ID + "&editor=1",
	})
}

func (h *Handle) workbenchBlock(c *gin.Context, blockID, returnURL string) {
	block, err := h.svc.BlockByID(c.Request.Context(), blockID)
	if err != nil || block == nil {

		if err != nil {
			logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("blockId", blockID).
				Error(err, "全局块读取失败")
		}
		response.ErrorWithMessage(c, http.StatusNotFound, workbenchenums.ErrBlockNotFound)
		return
	}
	documentJSON, err := json.Marshal(block.Document)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("blockId", blockID).
			Error(err, "块文档序列化失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrBlockEncodeFailed)
		return
	}
	meta := gin.H{

		"mediaBaseUrl":     upload.BaseURL(),
		"businessPresets":  presets.BusinessPresets(),
		"componentActions": builder.ComponentActions(),
		"target":           workbenchTargetOf(EditTargetBlock),
		"pageId":           block.ID,
		"projectId":        block.ProjectID,
		"saveBase":         "block",
		"blockName":        block.Name,
		"kind":             block.Kind,
		"blocks":           h.svc.BlockSummaries(c.Request.Context(), block.ProjectID),
		"draftPath":        "",
		"version":          block.Version,
	}

	if back := safepath.LocalReturnPath(returnURL); back != "" {
		meta["returnUrl"] = back
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("blockId", blockID).
			Error(err, "工作台编辑器元数据序列化失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrEditorMetaEncodeFailed)
		return
	}
	schemas, err := componentsForCanvas()
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("blockId", blockID).
			Error(err, "组件 schema 生成失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrComponentSchemaBuildFailed)
		return
	}
	schemasJSON, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("blockId", blockID).
			Error(err, "组件 schema 序列化失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrComponentSchemaEncodeFailed)
		return
	}
	pageview.RenderPage(c, CanvasLayoutTemplate, &CanvasPageResp{
		Title:      workbenchShortText(c, workbenchenums.TitleBlockPrefix) + block.Name,
		PageID:     block.ID,
		IsBlock:    true,
		Version:    block.Version,
		Document:   utils.JsonSafe(string(documentJSON)),
		Meta:       utils.JsonSafe(string(metaJSON)),
		Schemas:    utils.JsonSafe(string(schemasJSON)),
		JSVer:      workbenchservice.StaticJSVersion(),
		PreviewURL: "/workbench/block/preview?id=" + block.ID + "&editor=1",
	})
}

func (h *Handle) workbenchTemplate(c *gin.Context, templateID, rawEntityType, rawEntityID, rawProjectID string) {
	if !h.svc.ContentTemplatesReady() {

		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).
			Warn("内容模板编辑能力未装配")
		response.ErrorWithMessage(c, http.StatusServiceUnavailable, workbenchenums.ErrContentTemplateEditNotAssembled)
		return
	}

	tpl, err := h.svc.TemplateByID(c.Request.Context(), templateID, "")
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("templateId", templateID).
			Error(err, "内容模板读取失败")
		response.ErrorWithMessage(c, http.StatusNotFound, workbenchenums.ErrTemplateNotFound)
		return
	}

	noEntity := contenttemplatecontract.IsStructureTemplateType(tpl.EntityType)
	entityID := strings.TrimSpace(rawEntityID)
	entityType := strings.TrimSpace(rawEntityType)
	if entityType == "" || noEntity {

		entityType = tpl.EntityType
	}
	if noEntity {

		entityID = ""
	} else if entityID == "" {

		response.ErrorWithMessage(c, http.StatusBadRequest,
			strings.ReplaceAll(workbenchShortText(c, workbenchenums.ErrPreviewEntityIDRequired), "{type}", entityType))
		return
	}

	if !noEntity && h.templatePreview == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("mode", "template-preview").
			Warn("模板预览能力未装配")
		response.ErrorWithMessage(c, http.StatusServiceUnavailable, workbenchenums.ErrContentTemplateEditNotAssembled)
		return
	}
	if noEntity && h.pages == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("mode", "structure-preview").
			Warn("无实体模板预览能力未装配")
		response.ErrorWithMessage(c, http.StatusServiceUnavailable, workbenchenums.ErrStructureTemplatePreviewNotAssembled)
		return
	}
	projectID := strings.TrimSpace(rawProjectID)
	documentJSON, err := json.Marshal(tpl.DraftDocument)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("templateId", templateID).
			Error(err, "模板文档序列化失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrTemplateEncodeFailed)
		return
	}
	metaJSON, err := json.Marshal(gin.H{

		"mediaBaseUrl":     upload.BaseURL(),
		"businessPresets":  presets.BusinessPresets(),
		"componentActions": builder.ComponentActions(),
		"target":           workbenchTargetOf(EditTargetTemplate),
		"pageId":           tpl.ID,
		"saveBase":         "template",
		"templateName":     tpl.Name,
		"entityType":       entityType,
		"entityId":         entityID,
		"noEntity":         noEntity,
		"blocks":           h.svc.BlockSummaries(c.Request.Context(), projectID),
		"projectId":        projectID,
		"draftPath":        "",
		"version":          tpl.DraftVersion,
	})
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("templateId", templateID).
			Error(err, "工作台编辑器元数据序列化失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrEditorMetaEncodeFailed)
		return
	}
	schemas, err := componentsForCanvas()
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("templateId", templateID).
			Error(err, "组件 schema 生成失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrComponentSchemaBuildFailed)
		return
	}
	schemasJSON, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("templateId", templateID).
			Error(err, "组件 schema 序列化失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, workbenchenums.ErrComponentSchemaEncodeFailed)
		return
	}
	previewQS := workbenchservice.TemplatePreviewQuery(tpl.ID, entityType, entityID, projectID)
	pageview.RenderPage(c, CanvasLayoutTemplate, &CanvasPageResp{
		Title:      workbenchShortText(c, workbenchenums.TitleTemplatePrefix) + tpl.Name,
		PageID:     tpl.ID,
		IsBlock:    false,
		IsTemplate: true,

		IsStructureTemplate: noEntity,
		Document:            utils.JsonSafe(string(documentJSON)),
		Meta:                utils.JsonSafe(string(metaJSON)),
		Schemas:             utils.JsonSafe(string(schemasJSON)),
		PreviewQS:           previewQS,
		JSVer:               workbenchservice.StaticJSVersion(),
		PreviewURL:          "/workbench/template/preview?" + previewQS,
	})
}

const (
	EditTargetPage     = "page"
	EditTargetBlock    = "block"
	EditTargetTemplate = "template"

	EditTargetInstance = "instance"
)

// TargetEndpoint 是编辑目标保存端点事实。
type TargetEndpoint struct {
	Path string `json:"path"`
}

// TargetSaveBody 是编辑目标保存请求体字段映射。
type TargetSaveBody struct {
	IDKey string `json:"idKey"`

	DocumentKey string `json:"documentKey"`

	VersionKey string `json:"versionKey,omitempty"`

	PathKey string `json:"pathKey,omitempty"`

	Extras map[string]string `json:"extras,omitempty"`
}

// TargetCapabilities 是编辑目标声明的可用操作。
type TargetCapabilities struct {
	Publish  bool `json:"publish"`
	Build    bool `json:"build"`
	Rollback bool `json:"rollback"`
	History  bool `json:"history"`
	URL      bool `json:"url"`
}

// EditTarget 是工作台编辑目标：保存端点、字段映射与能力。
type EditTarget struct {
	Type     string             `json:"type"`
	Save     TargetEndpoint     `json:"save"`
	SaveBody TargetSaveBody     `json:"saveBody"`
	Caps     TargetCapabilities `json:"caps"`
}

var workbenchTargets = map[string]EditTarget{
	EditTargetPage: {
		Type: EditTargetPage,
		Save: TargetEndpoint{Path: "/api/page/draft/save"},
		SaveBody: TargetSaveBody{
			IDKey: "id", DocumentKey: "draftDocument",
			VersionKey: "expectedVersion", PathKey: "draftPath",
		},

		Caps: TargetCapabilities{Publish: true, Build: true, Rollback: true, History: true, URL: true},
	},
	EditTargetBlock: {
		Type: EditTargetBlock,
		Save: TargetEndpoint{Path: "/admin/blocks/save-content"},
		SaveBody: TargetSaveBody{
			IDKey: "id", DocumentKey: "document", VersionKey: "expectedVersion",
			Extras: map[string]string{"name": "blockName"},
		},

		Caps: TargetCapabilities{},
	},
	EditTargetTemplate: {
		Type:     EditTargetTemplate,
		Save:     TargetEndpoint{Path: "/api/contenttemplate/update"},
		SaveBody: TargetSaveBody{IDKey: "id", DocumentKey: "draftDocument"},

		Caps: TargetCapabilities{},
	},

	EditTargetInstance: {
		Type: EditTargetInstance,
		Save: TargetEndpoint{Path: "/workbench/instance/save"},
		SaveBody: TargetSaveBody{
			IDKey: "id", DocumentKey: "draftDocument",
			Extras: map[string]string{"projectId": "projectId"},
		},
		Caps: TargetCapabilities{},
	},
}

func workbenchTargetOf(targetType string) EditTarget {
	target, ok := EditTargetFor(targetType)
	if !ok {
		panic("工作台编辑目标未注册: " + targetType)
	}
	return target
}

// EditTargetFor 按类型返回编辑目标。
func EditTargetFor(targetType string) (EditTarget, bool) {
	t, ok := workbenchTargets[targetType]
	return t, ok
}
