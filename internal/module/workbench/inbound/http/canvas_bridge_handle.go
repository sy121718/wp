package workbenchhttp

import (
	"net/http"
	"strconv"
	"strings"

	pagecontract "go_wp/internal/module/page/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// PreviewContext 把查询串里的预览状态注入请求上下文；非法取值在绑定期直接拒绝。
func PreviewContext(c *web.Ctx) {
	req, err := binding.ParseQuery[workbenchdto.PreviewStateReq](c)
	if err != nil {
		pageview.FailParam(c, "workbench")
		c.Abort()
		return
	}
	c.SetRequest(c.Request().WithContext(source.WithPreviewState(c.Request().Context(), req.PreviewState)))
	c.Next()
}

// Preview 预览页面草稿。
func (h *Handle) Preview(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[workbenchdto.PreviewQueryReq](c)
	if err != nil {
		return nil, err
	}
	pageID := strings.TrimSpace(req.ID)
	if pageID == "" {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrMissingPageID), http.StatusBadRequest)
	}
	page, err := h.svc.PageByID(c.Request().Context(), pageID)
	if err != nil {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrPageNotFound), http.StatusNotFound)
	}
	return nil, h.renderPreviewPage(c, page.ID, page.DraftDocument, page.ProjectID, page.DraftPath, req.Editor == "1", req.Lang, workbenchservice.PreviewDocPage)
}

// BlockPreview 预览全局块。
func (h *Handle) BlockPreview(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[workbenchdto.PreviewQueryReq](c)
	if err != nil {
		return nil, err
	}
	blockID := strings.TrimSpace(req.ID)
	if blockID == "" {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrMissingBlockID), http.StatusBadRequest)
	}
	block, err := h.svc.BlockByID(c.Request().Context(), blockID)
	if err != nil || block == nil {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrBlockNotFound), http.StatusNotFound)
	}
	return nil, h.renderBlockPreview(c, block.ID, block.ProjectID, block.Document,
		req.EntityType, req.EntityID, req.ProjectID, req.Lang, req.Editor == "1")
}

// PreviewDraft 用表单提交的草稿预览页面。
func (h *Handle) PreviewDraft(c *web.Ctx) (web.Result, error) {
	req, bindErr := binding.Form[workbenchdto.PreviewDraftReq](c)
	if bindErr != nil {
		return nil, bindErr
	}
	pageID := strings.TrimSpace(req.ID)
	document := json.RawMessage(req.DraftDocument)
	version, err := strconv.ParseInt(strings.TrimSpace(req.ExpectedVersion), 10, 64)
	if pageID == "" || err != nil || len(document) == 0 {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrDraftDecodeFailed), http.StatusBadRequest)
	}
	page, err := h.svc.PageByID(c.Request().Context(), pageID)
	if err != nil {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrPageNotFound), http.StatusNotFound)
	}
	if version != page.DraftVersion {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrDraftVersionStale), http.StatusConflict)
	}
	return nil, h.renderPreviewPage(c, page.ID, document, page.ProjectID, page.DraftPath, true, previewLang(c, req.Lang), workbenchservice.PreviewDocPage)
}

// PreviewCandidate 在不创建 pages 记录、不占用正式路径、不写导航的前提下编译候选页面（P01）。
func (h *Handle) PreviewCandidate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[workbenchdto.PreviewCandidateReq](c)
	if err != nil {
		return nil, err
	}
	if len(req.DraftDocument) == 0 || strings.TrimSpace(req.ProjectID) == "" {
		return nil, facing.WithStatus(facing.New(workbenchenums.ErrDraftDecodeFailed), http.StatusBadRequest)
	}
	vp := strings.ToLower(strings.TrimSpace(req.Viewport))
	if vp != "mobile" {
		vp = "desktop"
	}
	html, _, rerr := h.svc.RenderPreview(c.Request().Context(), req.DraftDocument, strings.TrimSpace(req.ProjectID), strings.TrimSpace(req.DraftPath), strings.TrimSpace(req.Lang), false)
	if rerr != nil {
		return nil, rerr
	}
	return &workbenchdto.PreviewCandidateResp{
		HTML:      string(html),
		Viewport:  vp,
		ProjectID: strings.TrimSpace(req.ProjectID),
		SiteID:    strings.TrimSpace(req.SiteID),
		Lang:      strings.TrimSpace(req.Lang),
		DraftPath: strings.TrimSpace(req.DraftPath),
		Persisted: false,
	}, nil
}

// previewLang 取本次预览的语种：表单字段优先（草稿预览），其次查询串（GET 预览）。
func previewLang(c *web.Ctx, formLang string) string {
	if v := strings.TrimSpace(formLang); v != "" {
		return v
	}
	return previewQueryLang(c)
}

// previewQueryLang 读预览写端点的查询串语言：语言不是表单字段，仍走统一查询绑定。
func previewQueryLang(c *web.Ctx) string {
	req, err := binding.ParseQuery[workbenchdto.PreviewQueryReq](c)
	if err != nil {
		return ""
	}
	return req.Lang
}

// renderPreviewPage 在页面预览前把真实页面 ID 写入请求上下文，供译审快照加载使用。
func (h *Handle) renderPreviewPage(c *web.Ctx, pageID string, document json.RawMessage, projectID, currentPath string,
	withEditorBridge bool, lang string, kind workbenchservice.PreviewDocKind) error {
	c.SetRequest(c.Request().WithContext(pagecontract.WithPreviewPageID(c.Request().Context(), pageID)))
	return h.renderPreview(c, document, projectID, currentPath, withEditorBridge, lang, kind)
}

func (h *Handle) renderPreview(c *web.Ctx, document json.RawMessage, projectID, currentPath string,
	withEditorBridge bool, lang string, kind workbenchservice.PreviewDocKind) error {

	html, outcome, err := h.svc.RenderPreview(c.Request().Context(), document, projectID, currentPath,
		lang, withEditorBridge)
	switch outcome {
	case workbenchservice.PreviewOK:
		if withEditorBridge {
			markup, err := renderEditorBridge(string(html), canvasBridgeTr(c))
			if err != nil {
				return err
			}
			html = []byte(markup)
		}
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", html)
		return nil
	case workbenchservice.PreviewInvalidDocument:
		return facing.WithStatus(facing.New(workbenchenums.ErrDraftDecodeFailed), http.StatusBadRequest)
	case workbenchservice.PreviewCompileRejected:
		return previewCompileRejectedErr(c, document, kind, err)
	default:
		return facing.WithStatus(facing.New(response.InternalKey), http.StatusInternalServerError)
	}
}

// canvasBridgeTr 是注入给编辑器桥脚本的取词闭包。
//
// 桥脚本把菜单项文案嵌进 HTML 字符串（物理上不经过 Jet 模板），这是已登记的例外；
// 但取词本身仍走 pkg/response 的正式口，不直连 i18n。
func canvasBridgeTr(c *web.Ctx) func(key, fallback string) string {
	return func(key, fallback string) string {
		return response.MsgText(c, facing.Msg{Key: key, Fallback: fallback})
	}
}

// editorBridgePage 是桥片段模板的数据：外链脚本 URL 与运行期文案 JSON。
//
// 桥脚本运行在 sandbox 不透明源的画布 iframe 里，只注入一份静态脚本链接与
// 非执行的 JSON 数据块；脚本文案不再经服务端字符串替换写进内联脚本。
type editorBridgePage struct {
	ScriptURL string
	I18nJSON  string
}

func editorBridgeData(tr func(key, fallback string) string) editorBridgePage {
	texts := make(map[string]string, len(editorBridgeTexts))
	for _, it := range editorBridgeTexts {
		texts[it.Name] = tr(it.Key, it.Fallback)
	}
	raw, err := json.Marshal(texts)
	if err != nil {
		raw = []byte("{}")
	}
	// JSON 数据块嵌在 <script type="application/json"> 里：转义 < > & 防止提前闭合标签。
	safe := strings.NewReplacer("<", `\u003c`, ">", `\u003e`, "&", `\u0026`).Replace(string(raw))
	return editorBridgePage{
		ScriptURL: "/static/js/workbench/editor_bridge.js?v=" + templates.StaticJSVersion(),
		I18nJSON:  safe,
	}
}

var editorBridgeTexts = []struct{ Name, Key, Fallback string }{
	{"bridge.insert", workbenchenums.BridgeInsert, "插入组件"},
	{"bridge.editText", workbenchenums.BridgeEditText, "编辑文本"},
	{"bridge.copy", workbenchenums.BridgeCopy, "复制"},
	{"bridge.cut", workbenchenums.BridgeCut, "剪切"},
	{"bridge.pasteInside", workbenchenums.BridgePasteInside, "粘贴到内部"},
	{"bridge.moveUp", workbenchenums.BridgeMoveUp, "上移"},
	{"bridge.moveDown", workbenchenums.BridgeMoveDown, "下移"},
	{"bridge.delete", workbenchenums.BridgeDelete, "删除"},
	{"bridge.hoverLift", workbenchenums.BridgeHoverLift, "悬浮上浮"},
}

func jsSingleQuoted(s string) string {
	return strings.NewReplacer(
		`\`, `\\`,
		`'`, `\'`,
		"\r", `\r`,
		"\n", `\n`,
		"</", `<\/`,
	).Replace(s)
}

func renderEditorBridge(html string, tr func(key, fallback string) string) (string, error) {
	idx := templates.BodyEndIndex(html)
	if idx < 0 {
		return html, nil
	}
	script, err := templates.RenderFragment("workbench_editor_bridge", editorBridgeData(tr))
	if err != nil {
		return "", err
	}
	return html[:idx] + script + html[idx:], nil
}

// workbenchCompileFallback 是预览编译失败的中文兜底句。
const workbenchCompileFallback = "预览编译失败"

func workbenchFacingText(c *web.Ctx, key string) string {
	// 走统一消息出口：词库命中就用译文；缺词时 response 会记一条可定位的
	// logMissingMessage（key / lang / 调用处 / 路径）并交回归口文案。
	// 这里不能自己调 TranslateFunc 把兜底传空串 —— 那会把「缺词」变成页面上
	// 的空消息槽，既不可读也没有任何线索能查是哪条词缺了。
	return response.MsgText(c, facing.Msg{Key: key})
}

func workbenchCompileFallbackText(c *web.Ctx) string {
	return response.MsgText(c, facing.Msg{Key: workbenchenums.MsgCompileFailed, Fallback: workbenchCompileFallback})
}

func previewCompileRejectedErr(c *web.Ctx, document json.RawMessage, kind workbenchservice.PreviewDocKind, err error) error {

	logger.Scene(workbenchErrScene).
		With("path", c.Request().URL.Path).
		With("doc_kind", workbenchservice.PreviewDocKindName(kind)).
		Error(err, "预览编译失败")

	problem, key := workbenchservice.ClassifyPreviewRejection(document, kind, err)
	if problem != "" {
		// TODO(编码明细出口)：这里把「前缀 + problem」拼成一句，违反「编码明细只在出口
		// 逐段取词」。等 MsgCompileFailed 词条改成带 %s 的形态后，改成 key+"|"+problem，
		// 由 pkg/response 的 translate 逐段取词。
		return facing.WithStatus(facing.NewText(workbenchCompileFallbackText(c)+"："+problem), http.StatusUnprocessableEntity)
	}
	if key != "" {
		return facing.WithStatus(facing.New(key), http.StatusUnprocessableEntity)
	}

	return facing.WithStatus(facing.NewMessage(workbenchenums.MsgCompileFailed, workbenchCompileFallback), http.StatusUnprocessableEntity)
}
