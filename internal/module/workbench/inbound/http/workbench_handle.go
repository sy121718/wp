package workbenchhttp

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	navigationdto "go_wp/internal/module/navigation/dto"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	seoscore "go_wp/pkg/seo"
	pageview "go_wp/pkg/view"
)

func (h *Handle) InspectorNavigationCreate(c *gin.Context) {
	if h == nil || h.svc == nil || h.svc.NavigationPicker() == nil {

		pageview.FailStatus(c, http.StatusServiceUnavailable, workbenchErrScene, facing.New(response.InternalKey))
		return
	}
	// 检查器发起的是 urlencoded 表单（editor-app/host.js），只读 body、不合并 query。
	req, err := binding.ParseForm[workbenchdto.NavigationCreateReq](c)
	if err != nil {
		pageview.FailParam(c, workbenchErrScene)
		return
	}
	projectID, title := strings.TrimSpace(req.ProjectID), strings.TrimSpace(req.Title)
	path, kind := strings.TrimSpace(req.Path), strings.TrimSpace(req.Kind)
	if projectID == "" || title == "" || path == "" || kind == "" {
		pageview.FailParam(c, workbenchErrScene)
		return
	}
	created, err := h.svc.NavigationPicker().Create(c.Request.Context(), &navigationdto.CreateReq{
		ProjectID: projectID, Title: title, Path: path, Kind: kind,
	})
	if err != nil || created == nil {
		logger.Scene("workbench").With("user_id", builtin.CurrentUserID(c)).
			With("project_id", projectID).Error(err, "检查器新建菜单项失败")
		pageview.FailStatus(c, http.StatusBadRequest, workbenchErrScene, err)
		return
	}
	response.Success(c, workbenchdto.NavigationCreateResp{
		ID: created.ID, Title: created.Title, Path: created.Path, Kind: created.Kind,
		Label: workbenchservice.NavigationKindLabel(created.Kind, workbenchTrFunc(c)) + " · " + created.Title,
	})
}

func (h *Handle) SEOScore(c *gin.Context) {
	req, err := binding.ParseForm[workbenchdto.SEOScoreReq](c)
	if err != nil {
		pageview.FailParam(c, workbenchErrScene)
		return
	}
	document := json.RawMessage(req.DraftDocument)
	if len(document) == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, workbenchErrScene, workbenchShortError(workbenchenums.ErrDraftDocumentEmpty))
		return
	}
	res, err := seoscore.ScoreDocument(document, req.URL, requestScoreLang(c))
	if err != nil {
		response.BadRequestForPage(c, "seo_score", err)
		return
	}
	response.Success(c, res)
}

func requestScoreLang(c *gin.Context) string {
	return response.RequestLanguage(c)
}

// workbenchErrScene 是工作台日志场景。
const workbenchErrScene = "workbench"

var workbenchShortFallbacks = map[string]string{

	workbenchenums.ErrMissingPageID:           "缺少页面 id",
	workbenchenums.ErrPageNotFound:            "页面不存在",
	workbenchenums.ErrMissingBlockID:          "缺少块 id",
	workbenchenums.ErrBlockNotFound:           "全局块不存在",
	workbenchenums.ErrTemplateNotFound:        "模板不存在",
	workbenchenums.ErrTemplateParamRequired:   "缺少 template",
	workbenchenums.ErrPreviewParamsRequired:   "缺少 template / entityType / entityId",
	workbenchenums.ErrPreviewParamsIncomplete: "预览参数不完整",
	workbenchenums.ErrPreviewEntityIDRequired: "缺少预览样例实体 entityId（字段绑定预览需要一条真实 " +
		"{type} 记录）",
	workbenchenums.ErrDraftDecodeFailed:     "草稿文档解析失败",
	workbenchenums.ErrDraftVersionStale:     "草稿版本已更新，请刷新后重试",
	workbenchenums.ErrTemplateDocumentEmpty: "模板文档为空",
	workbenchenums.ErrInstanceNotFound:      "实例不存在",
	workbenchenums.ErrDraftDocumentEmpty:    "草稿文档为空",
	workbenchenums.ErrSaveParamsIncomplete:  "保存参数不完整",
	workbenchenums.ErrDetachConfirmRequired: "这次改动会让本商品转为独立文档：之后模板更新不再同步到这里；" +
		"想回到跟随时，在商品详情页点「重新套用预设」即可。继续保存？",

	workbenchenums.ErrInstanceEditNotAssembled:             "实例编辑能力未装配",
	workbenchenums.ErrContentTemplateEditNotAssembled:      "内容模板编辑能力未装配",
	workbenchenums.ErrContentTemplatePreviewNotAssembled:   "内容模板预览能力未装配",
	workbenchenums.ErrStructureTemplatePreviewNotAssembled: "无实体模板预览能力未装配",

	workbenchenums.ErrDraftEncodeFailed:           "草稿文档序列化失败",
	workbenchenums.ErrBlockEncodeFailed:           "块文档序列化失败",
	workbenchenums.ErrTemplateEncodeFailed:        "模板文档序列化失败",
	workbenchenums.ErrEditorMetaEncodeFailed:      "编辑器元数据序列化失败",
	workbenchenums.ErrComponentSchemaBuildFailed:  "组件 schema 生成失败",
	workbenchenums.ErrComponentSchemaEncodeFailed: "组件 schema 序列化失败",

	workbenchenums.TitleEditor:         "可视化编辑器",
	workbenchenums.TitleEditorPrefix:   "编辑器 · ",
	workbenchenums.TitleBlockPrefix:    "编辑块：",
	workbenchenums.TitleTemplatePrefix: "编辑模板：",
	workbenchenums.TitleInstance:       "自定义商品页",
	workbenchenums.ModeFollowTemplate:  "跟随模板中（模板更新会同步到这里）",
	workbenchenums.ModeDocument:        "独立文档（只影响这个商品）",

	workbenchenums.OutlineToggle:      "展开/收起",
	workbenchenums.OutlineHiddenHint:  "编辑期隐藏",
	workbenchenums.OutlineHiddenBadge: "隐",
	workbenchenums.OutlineLockedHint:  "已锁定",
	workbenchenums.OutlineLockedBadge: "锁",
	workbenchenums.OutlineOpUp:        "上移",
	workbenchenums.OutlineOpDown:      "下移",
	workbenchenums.OutlineOpDup:       "复制",
	workbenchenums.OutlineOpDel:       "删除",

	workbenchenums.InspectorSectionContent:    "内容",
	workbenchenums.InspectorSectionStyle:      "基础",
	workbenchenums.InspectorSectionLayout:     "布局",
	workbenchenums.InspectorSectionBackground: "背景",
	workbenchenums.InspectorSectionBorder:     "边框",
	workbenchenums.InspectorSectionTransform:  "变换",
	workbenchenums.InspectorSectionMotion:     "动效",
	workbenchenums.InspectorSectionHover:      "悬停",
	workbenchenums.InspectorSectionResponsive: "响应式",
	workbenchenums.InspectorSectionAdvanced:   "高级",

	workbenchenums.InspectorCorners:           "圆角",
	workbenchenums.InspectorCornerTopLeft:     "左上",
	workbenchenums.InspectorCornerTopRight:    "右上",
	workbenchenums.InspectorCornerBottomRight: "右下",
	workbenchenums.InspectorCornerBottomLeft:  "左下",
	workbenchenums.InspectorBpDesktop:         "桌面",
	workbenchenums.InspectorBpTablet:          "平板",
	workbenchenums.InspectorBpMobile:          "手机",
	workbenchenums.InspectorDirTop:            "上",
	workbenchenums.InspectorDirRight:          "右",
	workbenchenums.InspectorDirBottom:         "下",
	workbenchenums.InspectorDirLeft:           "左",
	workbenchenums.InspectorPhClasses:         "逗号或空格分隔，禁 sky- 前缀",
	workbenchenums.InspectorPhCSSDecls:        "只写样式/布局/动画属性，分号分隔，如 font-size:16px; padding:12px",
	workbenchenums.InspectorPhDimension:       "如 16px / 1.5rem",

	workbenchenums.InspectorNavAny:              "（不限）",
	workbenchenums.InspectorNavKindHeader:       "页眉",
	workbenchenums.InspectorNavKindHeaderMobile: "页眉（移动端）",
	workbenchenums.InspectorNavKindFooter:       "页脚",
	workbenchenums.InspectorNavKindFooterMobile: "页脚（移动端）",

	workbenchenums.InspectorRepeaterMoveUp:   "上移（面板一起移动）",
	workbenchenums.InspectorRepeaterMoveDown: "下移（面板一起移动）",
	workbenchenums.InspectorRepeaterRemove:   "删除该{noun}（同时删除对应面板）",
	workbenchenums.InspectorRepeaterMatched:  "{noun}与面板数量一致（{count}）：↑ ↓ 可整体调序，面板内容在画布中编辑。",
	workbenchenums.InspectorRepeaterMismatch: "数量不一致（{noun} {rows} 个 / 面板 {panels} 个），保存会被校验拦下：点「+ 添加」补齐，或删除多余标签。",
}

func workbenchShortText(c *gin.Context, key string) string {
	fallback, ok := workbenchShortFallbacks[key]
	if !ok {
		logger.Scene(workbenchErrScene).
			With("path", c.Request.URL.Path).
			Error(errors.New("workbench 短句未登记中文兜底"), "受控短句表缺条目")
		return response.InternalText(c)
	}
	return response.MsgText(c, facing.Msg{Key: key, Fallback: fallback})
}

// workbenchShortError 把受控短句的 key + 中文兜底交给统一失败出口取词。
func workbenchShortError(key string) error {
	if fallback, ok := workbenchShortFallbacks[key]; ok {
		return facing.NewMessage(key, fallback)
	}
	return facing.New(response.InternalKey)
}

func workbenchTrFunc(c *gin.Context) func(key string) string {
	return func(key string) string { return workbenchShortText(c, key) }
}
