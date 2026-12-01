package contenttemplatehttp

import (
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"net/http"
	"strings"

	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	"go_wp/pkg/response"
)

type Handle struct {
	svc contenttemplatecontract.ContentTemplateService
}

func NewHandle(svc contenttemplatecontract.ContentTemplateService) *Handle {
	return &Handle{svc: svc}
}

func (h *Handle) Create(c *gin.Context) {
	req, err := binding.ParseJSON[contenttemplatedto.CreateReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgCreateSuccess, res)
}

// Activate 接收标准表单，成功后由 Jet 返回统一成功片段。
func (h *Handle) Activate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[contenttemplatedto.ActivateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	if _, err := h.svc.Activate(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "contenttemplate", err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) Update(c *gin.Context) {
	req, err := binding.ParseJSON[contenttemplatedto.UpdateReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Update(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgUpdateSuccess, res)
}

// Delete 接收标准表单：id 表示单条，ids 表示批量，两种形态互斥；
// 同一次 BulkDelete 事务完成整批删除，成功走统一成功出口，失败走共享失败出口。
func (h *Handle) Delete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[contenttemplatedto.DeleteForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	id := strings.TrimSpace(form.ID)
	if (id == "") == (len(form.IDs) == 0) {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	req := &contenttemplatedto.BulkDeleteReq{IDs: form.IDs}
	if id != "" {
		req.IDs = []string{id}
	}
	if err := h.svc.BulkDelete(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

// defaultArticleDetailDocument 与 public/schema/defaults.sql 的文章默认详情模板一致
// （seed 159 等价物）：新建工程在下次 schema.Apply 之前没有默认模板，本入口用它作为起点。
const defaultArticleDetailDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"art-section","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"art-header","type":"core.articleHeader","props":{"dataMode":"current","layout":"stacked","titleTag":"h1","showCategory":true,"showExcerpt":true,"showAuthor":true,"showDate":true,"showReadTime":true,"showImage":true,"showShare":true}},{"id":"art-body-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":1,"mobile":1},"preset":{"desktop":"2-1"},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"art-content","type":"core.articleContent","props":{"dataMode":"current","showReadingBar":true}},{"id":"art-toc","type":"core.articleToc","props":{"dataMode":"current","sticky":true,"maxDepth":3}}]},{"id":"art-author","type":"core.authorBox","props":{"dataMode":"current"}},{"id":"art-postnav","type":"core.postNav","props":{"dataMode":"current","showThumb":true}},{"id":"art-comments","type":"core.entityComments","props":{"dataMode":"current"}}]}]}`

// CreateArticleTemplate 是内容模板页「新建文章详情模板」的页面写端点：
// 用默认文章结构建一套 detail 模板，成功后回到列表进入编辑入口。
func (h *Handle) CreateArticleTemplate(c *gin.Context) {
	req, err := binding.ParseForm[contenttemplatedto.ArticleTemplateCreateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if _, err := h.svc.Create(c.Request.Context(), &contenttemplatedto.CreateReq{
		EntityType:    "article",
		Name:          name,
		TemplateRole:  "detail",
		ProjectID:     projectID,
		DraftDocument: json.RawMessage(defaultArticleDetailDocument),
	}); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) Get(c *gin.Context) {
	req, err := binding.ParseQuery[contenttemplatedto.GetReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Get(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgDetailSuccess, res)
}

func (h *Handle) List(c *gin.Context) {
	req, err := binding.ParseQuery[contenttemplatedto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	list, err := h.svc.List(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgListSuccess, list)
}
