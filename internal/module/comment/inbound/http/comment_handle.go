package commenthttp

import (
	"net/http"

	"go_wp/pkg/binding"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"

	commentcontract "go_wp/internal/module/comment/contract"
	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	"go_wp/pkg/response"
)

type Handle struct {
	svc commentcontract.CommentService

	// projects 只在后台评论页的工程筛选里用到；未接工程读口时为 nil。
	projects commentProjectLister

	// lookup 把「评论对象关键词」解析成实体 id；未装配时筛选只按 id 精确匹配。
	lookup commentcontract.EntityLookup

	// pepper 是访客来源 IP 哈希盐（app.secret）。
	pepper string
}

func NewHandle(svc commentcontract.CommentService, projects commentProjectLister,
	lookup commentcontract.EntityLookup) *Handle {
	return &Handle{svc: svc, projects: projects, lookup: lookup}
}

func (h *Handle) AdminList(c *web.Ctx) {
	req, err := binding.ParseQuery[commentdto.AdminListReq](c)
	if err != nil {
		pageview.FailParam(c, "comment")
		return
	}
	res, err := h.svc.AdminList(c.Request().Context(), req)
	if err != nil {
		commentFail(c, err)
		return
	}
	response.Success(c, res)
}

// Review 接收标准表单，成功后由 Jet 返回完整结果句。
//
// 绑定走 binding.ParseForm（只读 body）；失败进入本端点声明的 HTML 失败片段，
// 不写 JSON —— 路由声明的是 `.Fragment()`。
func (h *Handle) Review(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[commentdto.ReviewReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "comment", facing.New(commentenums.ErrInvalidParam))
		return
	}
	req.ReviewerID = builtin.CurrentUserID(c)
	res, err := h.svc.Review(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, "comment", err)
		return
	}
	pageview.RenderFragment(c, "admin/comment/components/comment_review_result.html", web.Data{
		"Affected": reviewAffected(res),
		"Status":   reviewStatus(res),
	})
}

// reviewStatus 只交落定后的状态枚举，是否「通过」由模板判断。
func reviewStatus(res *commentdto.ReviewResp) string {
	if res == nil {
		return ""
	}
	return res.Status
}

func commentFail(c *web.Ctx, err error) {
	status := http.StatusInternalServerError
	fact, business := facing.FactOf(err)
	switch {
	case business && fact.Key == commentenums.ErrUnavailable:

		status = http.StatusServiceUnavailable
	case business:
		status = http.StatusBadRequest
	}
	pageview.FailStatus(c, status, "comment", err)
}

func reviewAffected(res *commentdto.ReviewResp) int64 {
	if res == nil {
		return 0
	}
	return res.Affected
}
