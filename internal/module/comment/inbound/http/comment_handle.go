package commenthttp

import (
	"go_wp/internal/middleware/builtin"
	commentcontract "go_wp/internal/module/comment/contract"
	commentdto "go_wp/internal/module/comment/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type Handle struct {
	svc commentcontract.CommentService

	// projects 只在后台评论页的工程筛选里用到；未接工程读口时为 nil。
	projects commentProjectLister

	// pepper 是访客来源 IP 哈希盐（app.secret）。
	pepper string
}

func NewHandle(svc commentcontract.CommentService, projects commentProjectLister) *Handle {
	return &Handle{svc: svc, projects: projects}
}

func (h *Handle) AdminList(c *web.Ctx) (any, error) {
	req, err := binding.Query[commentdto.AdminListReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	return h.svc.AdminList(ctx, req)
}

// Review 接收标准表单，成功后由 Jet 返回完整结果句。
//
// 绑定走 binding.Form（只读 body）；失败进入本端点声明的 HTML 失败片段，
// 不写 JSON —— 路由声明的是 `.Fragment()`。
func (h *Handle) Review(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[commentdto.ReviewReq](c)
	if err != nil {
		return nil, err
	}
	req.ReviewerID = builtin.CurrentUserID(c)
	ctx := c.Request().Context()
	res, err := h.svc.Review(ctx, req)
	if err != nil {
		return nil, err
	}
	return web.Data{
		"Affected": reviewAffected(res),
		"Status":   reviewStatus(res),
	}, nil
}

// reviewStatus 只交落定后的状态枚举，是否「通过」由模板判断。
func reviewStatus(res *commentdto.ReviewResp) string {
	if res == nil {
		return ""
	}
	return res.Status
}

func reviewAffected(res *commentdto.ReviewResp) int64 {
	if res == nil {
		return 0
	}
	return res.Affected
}
