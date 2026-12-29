package securityhttp

import (
	"go_wp/internal/middleware/builtin"
	securitycontract "go_wp/internal/module/security/contract"
	securitydto "go_wp/internal/module/security/dto"
	securityenums "go_wp/internal/module/security/enums"
	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/geoip"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/platform"
	"go_wp/pkg/risk"
	"go_wp/pkg/waf"
	"go_wp/pkg/web"
)

type Module struct {
	Service  *securityservice.Service
	platform *platform.Platform
}
type SecurityDeps struct {
	Detector *risk.Detector
	RiskMode risk.Mode
	Platform *platform.Platform
	Engine   *waf.Engine
	Admins   securitycontract.AdminReader
	GeoIP    *geoip.Reader
}

func NewSecurityModule(d SecurityDeps) *Module {
	return &Module{Service: securityservice.NewService(d.Platform.DB, d.Engine, d.Admins, d.GeoIP, d.RiskMode, d.Detector), platform: d.Platform}
}
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{Name: "security", Tables: []string{"sys_security_settings", "sys_security_events", "sys_security_reviews"}, I18nShards: []string{"security"}}
}
func (m *Module) ModuleManifest() modulekit.Manifest { return Manifest() }
func (m *Module) Tasks() []lifecycle.BackgroundTask {
	return []lifecycle.BackgroundTask{{Name: "security.observe", Start: m.Service.Start}}
}

func (m *Module) Setup() {
	if m == nil || m.Service == nil || m.platform == nil || m.platform.AdminPages == nil {
		return
	}
	h := &Handle{svc: m.Service}
	g := m.platform.AdminPages.Scene("security")
	g.GET("/security", mw.PageAuthz("/admin/security"), h.Overview).Page("admin/security/security.html").Name("admin.security.overview")
	g.GET("/security/websites", mw.PageAuthz("/admin/security"), h.State).Page("admin/security/security.html").Name("admin.security.websites")
	g.GET("/security/events", mw.PageAuthz("/admin/security"), h.Events).Page("admin/security/security.html").Name("admin.security.events")
	g.GET("/security/lists", mw.PageAuthz("/admin/security"), h.State).Page("admin/security/security.html").Name("admin.security.lists")
	g.GET("/security/screen", mw.PageAuthz("/admin/security"), h.Overview).Page("admin/security/security.html").Name("admin.security.screen")
	g.GET("/security/regions", mw.PageAuthz("/admin/security"), h.State).Page("admin/security/security.html").Name("admin.security.regions")
	g.GET("/security/traffic", mw.PageAuthz("/admin/security"), h.Traffic).Page("admin/security/security.html").Name("admin.security.traffic")
	g.GET("/security/rules", mw.PageAuthz("/admin/security"), h.State).Page("admin/security/security.html").Name("admin.security.rules")
	g.GET("/security/exclusive", mw.PageAuthz("/admin/security"), h.State).Page("admin/security/security.html").Name("admin.security.exclusive")
	g.GET("/security/reports", mw.PageAuthz("/admin/security"), h.Overview).Page("admin/security/security.html").Name("admin.security.reports")
	g.GET("/security/settings", mw.PageAuthz("/admin/security"), h.State).Page("admin/security/security.html").Name("admin.security.settings")
	g.POST("/security/feedback", mw.CasbinMiddlewareForPath("/admin/security/settings"), h.Feedback).OnSuccess(securityenums.MsgFeedbackSaved)
	g.POST("/security/settings", mw.CasbinMiddlewareForPath("/admin/security/settings"), h.SaveSettings).OnSuccess(securityenums.MsgSaved)
}

type Handle struct{ svc *securityservice.Service }

func (h *Handle) Overview(c *web.Ctx) (any, error) {
	q, err := binding.Query[securitydto.StatisticsQuery](c)
	if err != nil {
		return nil, err
	}
	state, err := h.svc.State(c.Context(), builtin.CurrentUserID(c))
	if err != nil {
		return nil, err
	}
	statistics, err := h.svc.Statistics(c.Context(), builtin.CurrentUserID(c), q)
	if err != nil {
		return nil, err
	}
	c.Assign("Statistics", statistics)
	return state, nil
}

func (h *Handle) Events(c *web.Ctx) (any, error) {
	q, err := binding.Query[securitydto.EventQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.Report(c.Context(), builtin.CurrentUserID(c), q)
}

func (h *Handle) Traffic(c *web.Ctx) (any, error) {
	q, err := binding.Query[securitydto.ReviewQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.Traffic(c.Context(), builtin.CurrentUserID(c), q)
}

func (h *Handle) State(c *web.Ctx) (any, error) {
	return h.svc.State(c.Context(), builtin.CurrentUserID(c))
}
func (h *Handle) SaveSettings(c *web.Ctx) error {
	req, err := binding.Form[securitydto.SettingsReq](c)
	if err != nil {
		return err
	}
	return h.svc.SaveSettings(c.Context(), builtin.CurrentUserID(c), req)
}

func (h *Handle) Feedback(c *web.Ctx) error {
	req, err := binding.Form[securitydto.FeedbackReq](c)
	if err != nil {
		return err
	}
	return h.svc.Feedback(c.Context(), builtin.CurrentUserID(c), req)
}
