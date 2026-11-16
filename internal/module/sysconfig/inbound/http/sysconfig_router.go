package sysconfighttp

import (
	"context"
	"go_wp/internal/middleware/builtin"
	"net/http"

	"github.com/gin-gonic/gin"

	pagecontract "go_wp/internal/module/page/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	sysconfigmodel "go_wp/internal/module/sysconfig/model"
	sysconfigi18nvalues "go_wp/internal/module/sysconfig/outbound/i18nvalues"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[sysconfigcontract.Service](wiring.KeySysConfigService, SetupSysConfigRoutes)
}

// SetupSysConfigRoutes 构造系统配置服务、挂 API 与后台页面，并把两个读口交给容器。
func SetupSysConfigRoutes(caps *wiring.Caps) sysconfigcontract.Service {
	svc := sysconfigservice.NewService(sysconfigmodel.NewSysConfigModel(wiring.DB(caps)), func() {
		i18n.Invalidate()
		pages, ok := wiring.Try[pagecontract.PageService](caps, pagecontract.CapPageService)
		if !ok {
			return
		}
		if err := pages.MarkStaleForI18n(context.Background()); err != nil {
			logger.Scene("sysconfig").Error(err, "系统配置保存后标记全站待重建失败")
		}
	})
	i18n.SetValueLoader(sysconfigi18nvalues.New(svc).Load)

	h := NewAdminHandle(svc)

	g := wiring.AuthorizedAPI(caps).Group("/sysconfig")
	g.GET("/get", h.APIList)
	g.POST("/save", h.APISave)
	g.POST("/system/save", pageview.HTMLFragment, h.APISystemSave)

	SetupSysConfigPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), h)

	caps.Provide(wiring.KeySysConfigService, svc)
	// 字典读口与配置服务是同一份配置缓存的两个出口。
	caps.Provide(wiring.KeySysConfigDict, svc)
	return svc
}

func (h *AdminHandle) APIList(c *gin.Context) {
	groups, err := h.svc.ListGroups(c.Request.Context())
	if err != nil {

		status := http.StatusInternalServerError
		if response.IsBusinessError(err) {
			status = http.StatusBadRequest
		}
		response.ErrorAuto(c, status, "sysconfig", err)
		return
	}
	response.Success(c, gin.H{"groups": groups})
}

func (h *AdminHandle) APISave(c *gin.Context) {
	req, err := binding.ParseJSON[sysconfigdto.SetGroupReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	req.UpdateBy = int64(builtin.CurrentUserID(c))
	res, err := h.svc.SetGroup(c.Request.Context(), req)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusConflict, response.MessageOf(c, "sysconfig", err))
		return
	}
	response.SuccessWithMessage(c, sysconfigenums.MsgGroupSaved, res)
}
