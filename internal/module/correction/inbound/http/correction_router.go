package correctionhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	correctioncontract "go_wp/internal/module/correction/contract"
	correctionenums "go_wp/internal/module/correction/enums"
	correctionservice "go_wp/internal/module/correction/service"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// CorrectForm 是更正抽屉提交的原始表单（字段按 field_<列名> 扁平提交）。
type CorrectForm struct {
	ProjectID string `form:"projectId"`
	DocType   string `form:"docType"`
	DocID     string `form:"docId"`
	Reason    string `form:"reason"`
}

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

// Apply 执行一次更正：把 field_<列名> 收成 changes 白名单，交 service 校验与落库。
func (h *correctionHandle) Apply(c *gin.Context) {
	form, err := binding.ParseForm[CorrectForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "correction", correctionenums.Err(correctionenums.ErrReasonRequired))
		return
	}
	req := &correctioncontract.CorrectReq{
		ProjectID: strings.TrimSpace(form.ProjectID), DocType: strings.TrimSpace(form.DocType),
		DocID: strings.TrimSpace(form.DocID), Reason: strings.TrimSpace(form.Reason),
		Changes: collectFieldChanges(c), OperatorName: builtin.OperatorName(c),
	}
	if _, cerr := h.svc.Correct(c.Request.Context(), req); cerr != nil {
		pageview.FailScene(c, "correction", cerr)
		return
	}
	pageview.Success(c)
}

// collectFieldChanges 把 field_<列名> 收成「列名 → 值」；列名白名单由 service 按 DocSpec 校验。
func collectFieldChanges(c *gin.Context) map[string]string {
	changes := map[string]string{}
	for key, vals := range c.Request.Form {
		if !strings.HasPrefix(key, "field_") || len(vals) == 0 {
			continue
		}
		col := strings.TrimSpace(strings.TrimPrefix(key, "field_"))
		if col != "" {
			changes[col] = vals[0]
		}
	}
	return changes
}
