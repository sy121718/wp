package businessentityhttp

import (
	"fmt"
	businessentityservice "go_wp/internal/module/businessentity/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/platform"
)

type Deps struct {
	Platform *platform.Platform
	Admin    businessentityservice.AdminPort
	Projects businessentityservice.ProjectPort
}
type Module struct {
	Service  *businessentityservice.Service
	platform *platform.Platform
}

func NewBusinessentityModule(d Deps) (*Module, error) {
	if d.Platform == nil {
		return nil, fmt.Errorf("businessentity 缺少平台依赖")
	}
	svc, err := businessentityservice.NewService(businessentityservice.Deps{DB: d.Platform.DB, Admin: d.Admin, Projects: d.Projects})
	if err != nil {
		return nil, err
	}
	return &Module{Service: svc, platform: d.Platform}, nil
}
func (m *Module) Setup() {
	h := &Handle{svc: m.Service}
	p := m.platform.AdminPages.Scene("businessentity")
	p.GET("/business-entities", mw.PageAuthz("/admin/business-entities"), h.Index).Page("admin/businessentity/index.html").Name("admin.businessentity.index")
	p.GET("/business-entities/detail", mw.PageAuthz("/admin/business-entities/detail"), h.Detail).Page("admin/businessentity/detail.html").Name("admin.businessentity.detail")
	p.POST("/business-entities/create", mw.PageAuthzAs("/admin/business-entities/create", "POST"), h.Create).Name("admin.businessentity.create")
	p.POST("/business-entities/bind-project", mw.PageAuthzAs("/admin/business-entities/bind-project", "POST"), h.BindProject).Name("admin.businessentity.bindProject")
	p.POST("/business-entities/members/save", mw.PageAuthzAs("/admin/business-entities/members/save", "POST"), h.SaveMember).Name("admin.businessentity.saveMember")
	p.POST("/business-entities/site-grants/save", mw.PageAuthzAs("/admin/business-entities/site-grants/save", "POST"), h.SaveSiteGrant).Name("admin.businessentity.saveSiteGrant")
	p.POST("/business-entities/status", mw.PageAuthzAs("/admin/business-entities/status", "POST"), h.Status).Name("admin.businessentity.status")
}
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{Name: "businessentity", Tables: []string{"business_entities", "business_entity_members", "business_entity_projects", "business_entity_resource_grants", "business_entity_site_grants"}, I18nShards: []string{"businessentity"}}
}
func (m *Module) ModuleManifest() modulekit.Manifest { return Manifest() }
