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
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/safepath"
	"go_wp/pkg/upload"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
)

// CanvasLayoutTemplate 是工作台编辑器画布布局模板。
const CanvasLayoutTemplate = "workbench/layout"

// Workbench 渲染工作台编辑器页面：按查询参数分流页面、全局块、模板与实例。
func (h *Handle) Workbench(c *gin.Context) {
	req, err := binding.ParseQuery[workbenchdto.EditorQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "workbench")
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
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.New(workbenchenums.ErrMissingPageID))
		return
	}

	page, err := h.svc.PageByID(c.Request.Context(), pageID)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "workbench", facing.New(workbenchenums.ErrPageNotFound))
		return
	}
	documentJSON, err := json.Marshal(page.DraftDocument)
	if err != nil {

		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).Error(err, "草稿文档序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrDraftEncodeFailed))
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
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrEditorMetaEncodeFailed))
		return
	}

	schemas, err := componentsForCanvas()
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).Error(err, "组件 schema 生成失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaBuildFailed))
		return
	}
	schemasJSON, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).Error(err, "组件 schema 序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaEncodeFailed))
		return
	}
	pageview.RenderPage(c, CanvasLayoutTemplate, &workbenchdto.CanvasPageResp{
		Title:       workbenchservice.WorkbenchTitle(page, workbenchTrFunc(c)),
		PageID:      page.ID,
		IsBlock:     false,
		DraftPath:   page.DraftPath,
		Version:     page.DraftVersion,
		Document:    utils.JsonSafe(string(documentJSON)),
		Meta:        utils.JsonSafe(string(metaJSON)),
		Schemas:     utils.JsonSafe(string(schemasJSON)),
		JSVer:       workbenchservice.StaticJSVersion(),
		EditorEntry: workbenchservice.EditorEntryURL(gin.Mode() == gin.ReleaseMode),
		PreviewURL:  "/workbench/preview?id=" + page.ID + "&editor=1",
	})
}

func (h *Handle) workbenchBlock(c *gin.Context, blockID, returnURL string) {
	block, err := h.svc.BlockByID(c.Request.Context(), blockID)
	if err != nil || block == nil {

		if err != nil {
			logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("blockId", blockID).
				Error(err, "全局块读取失败")
		}
		pageview.FailStatus(c, http.StatusNotFound, "workbench", facing.New(workbenchenums.ErrBlockNotFound))
		return
	}
	documentJSON, err := json.Marshal(block.Document)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("blockId", blockID).
			Error(err, "块文档序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrBlockEncodeFailed))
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
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrEditorMetaEncodeFailed))
		return
	}
	schemas, err := componentsForCanvas()
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("blockId", blockID).
			Error(err, "组件 schema 生成失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaBuildFailed))
		return
	}
	schemasJSON, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("blockId", blockID).
			Error(err, "组件 schema 序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaEncodeFailed))
		return
	}
	pageview.RenderPage(c, CanvasLayoutTemplate, &workbenchdto.CanvasPageResp{
		Title:       workbenchShortText(c, workbenchenums.TitleBlockPrefix) + block.Name,
		PageID:      block.ID,
		IsBlock:     true,
		Version:     block.Version,
		Document:    utils.JsonSafe(string(documentJSON)),
		Meta:        utils.JsonSafe(string(metaJSON)),
		Schemas:     utils.JsonSafe(string(schemasJSON)),
		JSVer:       workbenchservice.StaticJSVersion(),
		EditorEntry: workbenchservice.EditorEntryURL(gin.Mode() == gin.ReleaseMode),
		PreviewURL:  "/workbench/block/preview?id=" + block.ID + "&editor=1",
	})
}

func (h *Handle) workbenchTemplate(c *gin.Context, templateID, rawEntityType, rawEntityID, rawProjectID string) {
	if !h.svc.ContentTemplatesReady() {

		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).
			Warn("内容模板编辑能力未装配")
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrContentTemplateEditNotAssembled))
		return
	}

	tpl, err := h.svc.TemplateByID(c.Request.Context(), templateID, "")
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("templateId", templateID).
			Error(err, "内容模板读取失败")
		pageview.FailStatus(c, http.StatusNotFound, "workbench", facing.New(workbenchenums.ErrTemplateNotFound))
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

		entityMsg := strings.ReplaceAll(workbenchShortText(c, workbenchenums.ErrPreviewEntityIDRequired), "{type}", entityType)
		pageview.FailStatus(c, http.StatusBadRequest, "workbench", facing.NewText(entityMsg))
		return
	}

	if !noEntity && h.templatePreview == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("mode", "template-preview").
			Warn("模板预览能力未装配")
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrContentTemplateEditNotAssembled))
		return
	}
	if noEntity && h.pages == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("mode", "structure-preview").
			Warn("无实体模板预览能力未装配")
		pageview.FailStatus(c, http.StatusServiceUnavailable, "workbench", facing.New(workbenchenums.ErrStructureTemplatePreviewNotAssembled))
		return
	}
	projectID := strings.TrimSpace(rawProjectID)
	documentJSON, err := json.Marshal(tpl.DraftDocument)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("templateId", templateID).
			Error(err, "模板文档序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrTemplateEncodeFailed))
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
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrEditorMetaEncodeFailed))
		return
	}
	schemas, err := componentsForCanvas()
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("templateId", templateID).
			Error(err, "组件 schema 生成失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaBuildFailed))
		return
	}
	schemasJSON, err := json.Marshal(schemas)
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request.URL.Path).With("templateId", templateID).
			Error(err, "组件 schema 序列化失败")
		pageview.FailStatus(c, http.StatusInternalServerError, "workbench", facing.New(workbenchenums.ErrComponentSchemaEncodeFailed))
		return
	}
	previewQS := workbenchservice.TemplatePreviewQuery(tpl.ID, entityType, entityID, projectID)
	pageview.RenderPage(c, CanvasLayoutTemplate, &workbenchdto.CanvasPageResp{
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
		EditorEntry:         workbenchservice.EditorEntryURL(gin.Mode() == gin.ReleaseMode),
		PreviewURL:          "/workbench/template/preview?" + previewQS,
	})
}

const (
	EditTargetPage     = "page"
	EditTargetBlock    = "block"
	EditTargetTemplate = "template"

	EditTargetInstance = "instance"
)

var workbenchTargets = map[string]workbenchdto.EditTarget{
	EditTargetPage: {
		Type: EditTargetPage,
		Save: workbenchdto.TargetEndpoint{Path: "/api/page/draft/save"},
		SaveBody: workbenchdto.TargetSaveBody{
			IDKey: "id", DocumentKey: "draftDocument",
			VersionKey: "expectedVersion", PathKey: "draftPath",
		},

		Caps: workbenchdto.TargetCapabilities{Publish: true, Build: true, Rollback: true, History: true, URL: true},
	},
	EditTargetBlock: {
		Type: EditTargetBlock,
		Save: workbenchdto.TargetEndpoint{Path: "/admin/blocks/save-content"},
		SaveBody: workbenchdto.TargetSaveBody{
			IDKey: "id", DocumentKey: "document", VersionKey: "expectedVersion",
			Extras: map[string]string{"name": "blockName"},
		},

		Caps: workbenchdto.TargetCapabilities{},
	},
	EditTargetTemplate: {
		Type:     EditTargetTemplate,
		Save:     workbenchdto.TargetEndpoint{Path: "/api/contenttemplate/update"},
		SaveBody: workbenchdto.TargetSaveBody{IDKey: "id", DocumentKey: "draftDocument"},

		Caps: workbenchdto.TargetCapabilities{},
	},

	EditTargetInstance: {
		Type: EditTargetInstance,
		Save: workbenchdto.TargetEndpoint{Path: "/workbench/instance/save"},
		SaveBody: workbenchdto.TargetSaveBody{
			IDKey: "id", DocumentKey: "draftDocument",
			Extras: map[string]string{"projectId": "projectId"},
		},
		Caps: workbenchdto.TargetCapabilities{},
	},
}

func workbenchTargetOf(targetType string) workbenchdto.EditTarget {
	target, ok := EditTargetFor(targetType)
	if !ok {
		panic("工作台编辑目标未注册: " + targetType)
	}
	return target
}

// EditTargetFor 按类型返回编辑目标。
func EditTargetFor(targetType string) (workbenchdto.EditTarget, bool) {
	t, ok := workbenchTargets[targetType]
	return t, ok
}
