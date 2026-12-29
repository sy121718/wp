package commenthttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	commentdto "go_wp/internal/module/comment/dto"
	commentservice "go_wp/internal/module/comment/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type Handle struct {
	ListApproved     func(ctx context.Context, req *commentdto.ListReq) (res *commentdto.ListResp, err error)
	Submit           func(ctx context.Context, req *commentdto.SubmitReq) (res *commentdto.SubmitResp, err error)
	AdminList        func(ctx context.Context, req *commentdto.AdminListReq) (res *commentdto.AdminListResp, err error)
	review           func(ctx context.Context, req *commentdto.ReviewReq) (res *commentdto.ReviewResp, err error)
	entityTypeLabels func() []commentdto.EntityType

	// projects 只在后台评论页的工程筛选里用到；未接工程读口时为 nil。
	projects projectcontract.ProjectLister

	// pepper 是访客来源 IP 哈希盐（app.secret）。
	pepper string
}

func NewHandle(svc *commentservice.Service, projects projectcontract.ProjectLister) *Handle {
	return &Handle{
		ListApproved:     svc.ListApproved,
		Submit:           svc.Submit,
		AdminList:        svc.AdminList,
		review:           svc.Review,
		entityTypeLabels: svc.EntityTypeLabels,
		projects:         projects,
	}
}

// Review 接收标准表单，成功后由 Jet 返回完整结果句。
//
// 绑定走 binding.Form（只读 body）；失败进入本端点声明的 HTML 失败片段，
// 不写 JSON —— 路由声明的是 `.Fragment()`。
func (h *Handle) Review(c *web.Ctx) (any, error) {
	req, err := binding.Form[commentdto.ReviewReq](c)
	if err != nil {
		return nil, err
	}
	req.ReviewerID = builtin.CurrentUserID(c)
	res, err := h.review(c.Context(), req)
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
