package sysconfighttp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	sysconfigi18nvalues "go_wp/internal/module/sysconfig/outbound/i18nvalues"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// SetupSysConfigRoutes 只挂端点：配置服务由应用启动层构造后传入。
func SetupSysConfigRoutes(g *mw.RouteGroup, svc *sysconfigservice.Service) {
	if g == nil || svc == nil {
		return
	}
	h := NewAdminHandle(svc)
	group := g.Group("/sysconfig")
	group.GET("/get", h.APIList)
	group.POST("/save", h.APISave)
	group.POST("/system/save", pageview.HTMLFragment, h.APISystemSave)
}

// RegisterI18nValueLoader 把系统配置接成 i18n 的运行期读数来源；服务构造后由应用启动层调用一次。
func RegisterI18nValueLoader(svc *sysconfigservice.Service) {
	if svc == nil {
		return
	}
	i18n.SetValueLoader(sysconfigi18nvalues.New(svc).Load)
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

// SysConfigConfig 是 sysconfig 模块构造自身所需的依赖。
type SysConfigConfig struct {
	DB        *gorm.DB
	OnChanged func()
}

// SysConfigModule 是 sysconfig 模块的装配结果。
type SysConfigModule struct {
	Service *sysconfigservice.Service
}

// NewSysConfigModule 构造 sysconfig 服务。
func NewSysConfigModule(c SysConfigConfig) *SysConfigModule {
	return &SysConfigModule{Service: sysconfigservice.NewService(c.DB, c.OnChanged)}
}

// Setup 登记 i18n 读数来源，并挂载 sysconfig 的 API 与后台页面。
func (m *SysConfigModule) Setup(api *mw.RouteGroup, adminPages *gin.RouterGroup) {
	RegisterI18nValueLoader(m.Service)
	SetupSysConfigRoutes(api, m.Service)
	SetupSysConfigPages(adminPages, NewAdminHandle(m.Service))
}
