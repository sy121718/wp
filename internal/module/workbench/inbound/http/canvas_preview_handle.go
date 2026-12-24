package workbenchhttp

import (
	"net/http"
	"net/url"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

func (h *Handle) previewTemplateTarget(c *web.Ctx, templateID, projectID string) (*contenttemplatedto.TemplateResp, error) {
	if !h.svc.ContentTemplatesReady() {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrContentTemplateEditNotAssembled), http.StatusServiceUnavailable)
	}
	tpl, err := h.svc.TemplateByID(c.Request().Context(), templateID, projectID)
	if err != nil {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrTemplateNotFound), http.StatusNotFound)
	}
	return tpl, nil
}

// TemplatePreview 按查询串预览模板或呈现实例。
func (h *Handle) TemplatePreview(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[workbenchdto.TemplatePreviewQueryReq](c)
	if err != nil {
		return nil, err
	}
	withEditorBridge := req.Editor == "1"
	if instanceID := strings.TrimSpace(req.Instance); instanceID != "" {
		return nil, h.renderInstancePreview(c, instanceID, req.ProjectID, "", nil, withEditorBridge)
	}
	templateID := strings.TrimSpace(req.Template)
	if templateID == "" {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrTemplateParamRequired), http.StatusBadRequest)
	}
	projectID := req.ProjectID
	tpl, err := h.previewTemplateTarget(c, templateID, projectID)
	if err != nil {
		return nil, err
	}
	if contenttemplatecontract.IsEntitylessTemplate(tpl.EntityType, tpl.TemplateRole) {
		return nil, h.renderStructureTemplatePreview(c, tpl.DraftDocument, projectID, "", withEditorBridge)
	}
	if h.templatePreview == nil {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrContentTemplatePreviewNotAssembled), http.StatusServiceUnavailable)
	}
	entityType := strings.TrimSpace(req.EntityType)
	entityID := strings.TrimSpace(req.EntityID)
	if entityType == "" || entityID == "" {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrPreviewParamsRequired), http.StatusBadRequest)
	}
	return nil, h.renderTemplatePreview(c, templateID, entityType, entityID, projectID, "", nil, withEditorBridge)
}

// TemplatePreviewDraft 用表单提交的草稿预览模板或实例。
func (h *Handle) TemplatePreviewDraft(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[workbenchdto.TemplatePreviewDraftReq](c)
	if err != nil {
		return nil, err
	}
	templateID := strings.TrimSpace(req.ID)
	document := json.RawMessage(req.DraftDocument)
	if req.InstanceID != "" && len(document) > 0 {
		return nil, h.renderInstancePreview(c, req.InstanceID, req.ProjectID, req.Lang, document, true)
	}
	if templateID == "" || len(document) == 0 {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrPreviewParamsIncomplete), http.StatusBadRequest)
	}
	projectID := req.ProjectID
	tpl, err := h.previewTemplateTarget(c, templateID, projectID)
	if err != nil {
		return nil, err
	}
	if contenttemplatecontract.IsEntitylessTemplate(tpl.EntityType, tpl.TemplateRole) {
		return nil, h.renderStructureTemplatePreview(c, document, projectID, req.Lang, true)
	}
	if h.templatePreview == nil {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrContentTemplatePreviewNotAssembled), http.StatusServiceUnavailable)
	}
	entityType := strings.TrimSpace(req.EntityType)
	entityID := strings.TrimSpace(req.EntityID)
	if entityType == "" || entityID == "" {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrPreviewParamsIncomplete), http.StatusBadRequest)
	}
	return nil, h.renderTemplatePreview(c, templateID, entityType, entityID, projectID, req.Lang, document, true)
}

func (h *Handle) renderStructureTemplatePreview(c *web.Ctx, document json.RawMessage,
	projectID, rawLang string, withEditorBridge bool) error {
	if h.pages == nil {
		return facing.WithStatus(facing.New(workbenchenums.ErrStructureTemplatePreviewNotAssembled), http.StatusServiceUnavailable)
	}
	if len(document) == 0 {
		return facing.WithStatus(facing.New(workbenchenums.ErrTemplateDocumentEmpty), http.StatusBadRequest)
	}
	lang := strings.TrimSpace(rawLang)
	if lang == "" {
		lang = previewQueryLang(c)
	}
	return h.renderPreview(c, document, projectID, "", withEditorBridge, lang, workbenchservice.PreviewDocStructureTemplate)
}

func (h *Handle) renderTemplatePreview(c *web.Ctx, templateID, entityType, entityID, projectID, lang string,
	draftDocument json.RawMessage, withEditorBridge bool) error {
	return h.renderEntityPreview(c, &presentationdto.PreviewInstanceReq{
		EntityType: entityType, EntityID: entityID, TemplateID: templateID,
		ProjectID: projectID, Lang: strings.TrimSpace(lang), DraftDocument: draftDocument,
	}, withEditorBridge)
}

func (h *Handle) renderInstancePreview(c *web.Ctx, instanceID, projectID, lang string, document json.RawMessage, withEditorBridge bool) error {
	return h.renderEntityPreview(c, &presentationdto.PreviewInstanceReq{
		InstanceID: instanceID, ProjectID: projectID, Lang: strings.TrimSpace(lang), DraftDocument: document,
	}, withEditorBridge)
}

func (h *Handle) renderEntityPreview(c *web.Ctx, req *presentationdto.PreviewInstanceReq, withEditorBridge bool) error {
	if req != nil && strings.TrimSpace(req.Lang) == "" {
		req.Lang = previewQueryLang(c)
	}
	if h.templatePreview == nil {
		return facing.WithStatus(facing.New(workbenchenums.ErrContentTemplatePreviewNotAssembled), http.StatusServiceUnavailable)
	}
	res, err := h.templatePreview.PreviewInstance(c.Request().Context(), req)
	if err != nil {

		logger.Scene("content_template").With("path", c.Request().URL.Path).Error(err, "模板编译失败")

		message := workbenchCompileFallbackText(c)
		if key, ok := workbenchservice.TemplatePreviewFacingKey(err.Error()); ok {
			if text := workbenchFacingText(c, key); text != "" {
				message = text
			}
		}
		return facing.WithStatus(facing.NewText(message), http.StatusUnprocessableEntity)
	}
	html := res.HTML
	if withEditorBridge {
		html, err = renderEditorBridge(html, canvasBridgeTr(c))
		if err != nil {
			return err
		}
	}
	c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(html))
	return nil
}

// SetInstanceOverrideDeps 注入呈现实例服务；由模块构造期接齐。
func (h *Handle) SetInstanceOverrideDeps(instances presentationcontract.PresentationService) {
	h.instances = instances
}

func (h *Handle) workbenchInstance(c *web.Ctx, instanceID string, req *workbenchdto.EditorQueryReq) (*workbenchdto.CanvasPageResp, error) {
	if h.instances == nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).
			Warn("实例编辑能力未装配")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrInstanceEditNotAssembled), http.StatusServiceUnavailable)
	}
	ctx := c.Request().Context()
	inst, err := h.instances.Get(ctx, &presentationdto.GetReq{ID: instanceID, ProjectID: req.ProjectID})
	if err != nil {
		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("instanceId", instanceID).
			Error(err, "呈现实例读取失败")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrInstanceNotFound), http.StatusNotFound)
	}

	document := inst.Document
	if len(document) == 0 {

		return nil, facing.WithStatus(facing.New(workbenchenums.ErrInstanceNoDocument), http.StatusUnprocessableEntity)
	}
	documentJSON, derr := canvasDocument(document)
	if derr != nil {

		logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).With("instanceId", instanceID).
			Error(derr, "实例文档序列化失败")
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrDraftEncodeFailed), http.StatusInternalServerError)
	}

	renderMode := strings.TrimSpace(inst.RenderMode)
	if renderMode != presentationdto.RenderModeDocument {
		renderMode = presentationdto.RenderModeTemplate
	}
	langs, defaultLang, currentLang := h.canvasLangFacts(c, inst.ProjectID, req.Lang)
	meta := h.canvasMeta(c, EditTargetInstance, inst.ID, inst.ProjectID)
	meta.SaveBase = EditTargetInstance
	meta.Version = new(inst.DraftVersion)
	meta.EntityType = new(inst.EntityType)
	meta.EntityID = new(inst.EntityID)
	meta.InstanceMode = true
	meta.RenderMode = renderMode
	pq := url.Values{}
	pq.Set("instance", inst.ID)
	pq.Set("entityType", inst.EntityType)
	pq.Set("entityId", inst.EntityID)
	pq.Set("editor", "1")
	pq.Set("projectId", inst.ProjectID)
	if strings.TrimSpace(currentLang) != "" {
		pq.Set("lang", currentLang)
	}
	previewQS := pq.Encode()
	return renderCanvas(c, &meta, documentJSON, &workbenchdto.CanvasPageResp{
		TitleKind: "instance",
		Langs:     langs, DefaultLang: defaultLang, CurrentLang: currentLang,
		IsBlock:    false,
		IsTemplate: true,
		PreviewQS:  previewQS,
		PreviewURL: "/workbench/template/preview?" + previewQS,

		InstanceMode: true,
		RenderMode:   renderMode,
	})
}

// InstanceSave 保存实例的独立文档。
func (h *Handle) InstanceSave(c *web.Ctx) (web.Result, error) {
	if h.instances == nil {
		return nil, facing.WithStatus(facing.New(response.InternalKey), http.StatusServiceUnavailable)
	}
	body, err := binding.JSON[presentationdto.WorkbenchSaveReq](c)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(body.ID) == "" || len(body.DraftDocument) == 0 {
		return nil, workbenchShortError(workbenchenums.ErrSaveParamsIncomplete)
	}
	res, err := h.instances.SaveOverrideDocument(c.Request().Context(), body.Override())
	if err != nil {
		return nil, instanceSaveError(c, err)
	}
	data := map[string]any{"renderMode": presentationdto.RenderModeTemplate}
	if res != nil {
		data["draftVersion"] = res.DraftVersion
		if res.RenderMode != "" {
			data["renderMode"] = res.RenderMode
		}
	}
	return web.OK(data), nil
}

// 冲突只交付编辑器可处理的公开键，编译诊断仅记入日志。
func instanceSaveError(c *web.Ctx, err error) error {
	fact, _ := facing.FactOf(err)
	switch fact.Key {
	case presentationenums.ErrDraftClash:
		return response.WithErrorKey(presentationenums.DraftVersionConflict())
	case presentationenums.ErrDetachConfirmRequired:
		conflict := facing.WithStatus(workbenchShortError(workbenchenums.ErrDetachConfirmRequired), http.StatusConflict)
		return response.WithErrorKey(conflict)
	}
	logger.Scene(workbenchErrScene).With("path", c.Request().URL.Path).Error(err, "实例文档保存失败")
	public := facing.NewMessage(workbenchenums.MsgCompileFailed, workbenchCompileFallback)
	if key, ok := workbenchservice.InstanceSaveFacingKey(err.Error()); ok {
		public = facing.New(key)
	}
	return facing.WithStatus(public, http.StatusUnprocessableEntity)
}

// InstanceReapply 在编辑器内把独立文档实例切回「跟随云模板」模式。
func (h *Handle) InstanceReapply(c *web.Ctx) (web.Result, error) {
	if h.instances == nil {
		return nil, facing.WithStatus(facing.New(response.InternalKey), http.StatusServiceUnavailable)
	}
	req, err := binding.JSON[presentationdto.ReapplyPresetReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.instances.ReapplyPreset(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(map[string]any{"renderMode": res.RenderMode}), nil
}
