package pagehttp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/backpath"
	"go_wp/pkg/binding"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
)

// PageTranslationMissesTemplate 是内容缺译报告整页模板。
// errPagesServiceMissing 表示页面服务未装配（装配缺陷，不是用户输入问题）。
var errPagesServiceMissing = errors.New("pages service 未装配")

const PageTranslationMissesTemplate = "admin/page/page_translation_misses.html"

// translationCenterPath 是统一翻译中心的编辑入口：缺译行与语种操作都跳到这里。
const translationCenterPath = "/admin/translations/edit"

// pageOf 读页面明细（含所属工程）。
func (h *pagesAdminHandle) pageOf(c *gin.Context, pageID string) (*pagecontract.PageResp, error) {
	if h.pages == nil {
		return nil, errPagesServiceMissing
	}
	ctx := c.Request.Context()
	projectID, err := h.pages.ProjectOfPage(ctx, pageID)
	if err != nil {
		return nil, err
	}
	return h.pages.Detail(ctx, &pagecontract.DetailReq{ProjectID: projectID, ID: pageID})
}

// enabledLangsOf 给出工程启用的语言；取不到时退回默认语言。
func (h *pagesAdminHandle) enabledLangsOf(ctx context.Context, projectID string) []string {
	if h.projects != nil && strings.TrimSpace(projectID) != "" {
		if langs, err := h.projects.EnabledLangs(ctx, projectID); err == nil && len(langs) > 0 {
			return langs
		}
	}
	return []string{i18n.GetDefaultLang()}
}

// pageTranslationsBack 指向统一翻译中心里该页面的编辑入口。
func pageTranslationsBack(projectID, pageID, lang string) string {
	q := url.Values{"type": {"page"}, "entityId": {pageID}}
	if lang != "" {
		q.Set("lang", lang)
	}
	if projectID = strings.TrimSpace(projectID); projectID != "" {
		q.Set("projectId", projectID)
	}
	return translationCenterPath + "?" + q.Encode()
}

var translationBackMsg = translationMissBackMsg

func (h *pagesAdminHandle) TranslationMissesPage(c *gin.Context) {
	filter, err := binding.ParseQuery[pagedto.TranslationMissQueryReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	projectID, rows, errFact := h.translationMissFacts(c, filter.Project)
	pageview.RenderPage(c, PageTranslationMissesTemplate, h.translationMissPageData(c, projectID, rows, errFact))
}

// translationMissFacts 解析工程并取出缺译行；工程缺失时给界面事实，不报错。
func (h *pagesAdminHandle) translationMissFacts(c *gin.Context, projectFilter string) (string, []pagedto.TranslationMissResp, pageMsg) {
	projectID := strings.TrimSpace(projectFilter)
	if projectID == "" && h.projects != nil {
		if list, lerr := h.projects.List(c.Request.Context()); lerr == nil && len(list) == 1 {
			projectID = list[0].ID
		}
	}
	if projectID == "" {
		return "", nil, pageMsg{Key: pageenums.MsgTrProjNeeded,
			Fallback: "请先选择站点工程：缺译报告按工程统计"}
	}
	list, err := h.pages.UntranslatedPageLangs(c.Request.Context(), projectID)
	if err != nil {
		return projectID, nil, pageErrMsg(c, err)
	}
	return projectID, list, pageMsg{}
}

func (h *pagesAdminHandle) TranslationMissCancel(c *gin.Context) {
	req, err := binding.ParseForm[pagedto.PageLangFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	pageID := strings.TrimSpace(req.PageID)
	lang := strings.TrimSpace(req.Lang)
	if _, err := h.pages.ExcludePageLang(c.Request.Context(), pageID, lang); err != nil {
		translationMissJump(c, false, pageErrMsg(c, err))
		return
	}
	translationMissJump(c, true, pageMsg{Key: pageenums.TranslationMissCanceled,
		Fallback: "已取消该语言：产物已下线，它也不再出现在切换器 / hreflang / sitemap 里"})
}

func (h *pagesAdminHandle) translationMissPageData(c *gin.Context, projectID string, rows []pagedto.TranslationMissResp, errFact pageMsg) *pagedto.TranslationMissPageResp {
	token, terr := builtin.GetCSRFToken(c)
	if terr != nil {
		token = ""
	}

	projects := []projectdto.ProjectResp{}
	if h.projects != nil {
		if list, lerr := h.projects.List(c.Request.Context()); lerr == nil {
			projects = list
		}
	}
	return &pagedto.TranslationMissPageResp{
		CSRFToken:       token,
		Projects:        projects,
		SelectedProject: projectID,
		Rows:            rows,
		Err:             errFact,
	}
}

var translationMissBackKeys = []string{"project"}

const pageTranslationMissPath = "/admin/page-translation-misses"

func translationMissBack(c *gin.Context) string {
	return backpath.FromRequest(c.Request.URL.Query(), pageTranslationMissPath, "/admin", "page", translationMissBackKeys...)
}

var translationMissBackMsg = pageMsg{Key: pageenums.TranslationMissTitle, Fallback: "内容缺译报告"}

func translationMissJump(c *gin.Context, ok bool, msg pageMsg) {
	pageJump(c, ok, msg, translationMissBack(c), translationMissBackMsg)
}
