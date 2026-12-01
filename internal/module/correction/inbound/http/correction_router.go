package correctionhttp

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	correctioncontract "go_wp/internal/module/correction/contract"
	correctiondto "go_wp/internal/module/correction/dto"
	correctionservice "go_wp/internal/module/correction/service"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// CorrectionDeps 是 correction 模块的装配依赖。
type CorrectionDeps struct {
	Core *appcore.Core
}

// CorrectionModule 是更正框架的装配结果；业务模块从这里取 Service 注册自己的 DocSpec。
type CorrectionModule struct {
	Service *correctionservice.Service

	core *appcore.Core
}

func NewCorrectionModule(d CorrectionDeps) *CorrectionModule {
	return &CorrectionModule{Service: correctionservice.NewService(d.Core.DB), core: d.Core}
}

// Setup 把通用更正写端点挂到后台页面组。
// 更正权限由各业务模块在 sys_casbin_rule 里按更正端点登记（这里是模板端点，权限走 docType 归属模块）。
func (m *CorrectionModule) Setup() {
	if m == nil || m.Service == nil || m.core == nil || m.core.Platform == nil {
		return
	}
	p := m.core.Platform
	if p.AdminPages == nil {
		return
	}
	h := &correctionHandle{svc: m.Service}
	p.AdminPages.POST("/corrections/apply",
		builtin.CasbinMiddlewareForPath("/admin/corrections/apply"),
		pageview.HTMLFragment, h.Apply)
}

type correctionHandle struct{ svc correctioncontract.Service }

// Apply 执行一次更正：平行数组 fieldKey / fieldValue 由 DTO 收成 changes，
// 白名单由 service 按 DocSpec 校验；控制器只绑定 → 调 service → 出口。
func (h *correctionHandle) Apply(c *gin.Context) {
	form, err := binding.ParseForm[correctiondto.CorrectForm](c)
	if err != nil {
		pageview.FailParam(c, "correction")
		return
	}
	req := &correctioncontract.CorrectReq{
		ProjectID: strings.TrimSpace(form.ProjectID), DocType: strings.TrimSpace(form.DocType),
		DocID: strings.TrimSpace(form.DocID), Reason: strings.TrimSpace(form.Reason),
		Changes: form.Changes(), AttachmentIDs: form.AttachmentIDs,
		OperatorID: operatorIDOf(c), OperatorName: builtin.OperatorName(c),
	}
	if _, cerr := h.svc.Correct(c.Request.Context(), req); cerr != nil {
		pageview.FailScene(c, "correction", cerr)
		return
	}
	pageview.Success(c)
}

func operatorIDOf(c *gin.Context) string {
	return strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10)
}
