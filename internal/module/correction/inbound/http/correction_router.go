package correctionhttp

import (
	"go_wp/pkg/enums"
	"net/http"

	"go_wp/internal/middleware/builtin"
	correctioncontract "go_wp/internal/module/correction/contract"
	correctiondto "go_wp/internal/module/correction/dto"
	correctionservice "go_wp/internal/module/correction/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// CorrectionDeps 是 correction 模块的装配依赖。
type CorrectionDeps struct {
	Platform *platform.Platform
}

// CorrectionModule 是更正框架的装配结果；业务模块从这里取 Service 注册自己的 DocSpec。
type CorrectionModule struct {
	Service *correctionservice.Service

	platform *platform.Platform
}

func NewCorrectionModule(d CorrectionDeps) *CorrectionModule {
	return &CorrectionModule{Service: correctionservice.NewService(d.Platform.DB), platform: d.Platform}
}

// Setup 把通用更正写端点挂到后台页面组。
// 更正权限由各业务模块在 sys_casbin_rule 里按更正端点登记（这里是模板端点，权限走 docType 归属模块）。
func (m *CorrectionModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	if p.AdminPages == nil {
		return
	}
	h := &correctionHandle{svc: m.Service}
	p.AdminPages.Scene("correction").Fragment().POST("/corrections/apply",
		mw.CasbinMiddlewareForPath("/admin/corrections/apply"),
		h.Apply)
}

type correctionHandle struct{ svc correctioncontract.Service }

// Apply 执行一次更正：平行数组 fieldKey / fieldValue 由 DTO 收成 changes，
// 白名单由 service 按 DocSpec 校验；控制器只绑定 → 调 service → 出口。
func (h *correctionHandle) Apply(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[correctiondto.CorrectForm](c)
	if err != nil {
		return nil, err
	}
	if err := h.authorizeDocument(c, form.DocType); err != nil {
		return nil, err
	}
	req := form.Request(builtin.CurrentUserIDText(c), builtin.OperatorName(c))
	if _, cerr := h.svc.Correct(c.Request().Context(), req); cerr != nil {
		return nil, cerr
	}
	return web.Success(), nil
}

// authorizeDocument 与通用路由权限取交集。空路径不能传给 CasbinDecide，否则会回退到当前路由。
func (h *correctionHandle) authorizeDocument(c *web.Ctx, docType string) error {
	path := h.svc.WritePath(docType)
	if path == "" {
		return facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	if status, key := mw.CasbinDecide(c, path, http.MethodPost); status != 0 {
		return enums.AuthError(key)
	}
	return nil
}
