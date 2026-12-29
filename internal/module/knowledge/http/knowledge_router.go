package knowledgehttp

import (
	knowledgeservice "go_wp/internal/module/knowledge/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
)

// KnowledgeDeps 是知识库模块的依赖。
type KnowledgeDeps struct {
	Platform *platform.Platform
	Projects knowledgeservice.ProjectDirectory
}

// KnowledgeModule 是知识库装配结果。
type KnowledgeModule struct {
	Service *knowledgeservice.Service

	platform *platform.Platform
}

// NewKnowledgeModule 构造知识库服务。
func NewKnowledgeModule(d KnowledgeDeps) *KnowledgeModule {
	svc := knowledgeservice.New(d.Platform.DB, d.Projects)
	svc.Link(knowledgeservice.KnowledgeLinkDeps{
		CanListProjects: func(uid int64) (bool, error) { return mw.EnforceForUser(uid, "/api/project/list", "GET") },
		CanPublish: func(uid int64) (bool, error) {
			allowed, err := mw.EnforceForUser(uid, "/admin/knowledge", "GET")
			if err != nil || !allowed {
				return false, err
			}
			return mw.EnforceForUser(uid, "/admin/knowledge/platform/save", "POST")
		},
	})
	return &KnowledgeModule{
		Service:  svc,
		platform: d.Platform,
	}
}

// RegisterTaskHandlers 注册知识库异步任务消费者（由组合根统一调用）。
func (m *KnowledgeModule) RegisterTaskHandlers() {
	if m != nil && m.Service != nil {
		m.Service.RegisterTaskHandlers()
	}
}

// Setup 挂载知识库页面与检索/导入入口。
func (m *KnowledgeModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	h := NewKnowledgeHandle(m.Service)
	adminPages := p.AdminPages.Scene("knowledge")
	adminPages.GET("/knowledge", mw.PageAuthz("/admin/knowledge"), h.Page).Name("admin.knowledge.knowledge")
	adminPages.GET("/knowledge/retrieval", mw.PageAuthz("/admin/knowledge"), h.RetrievalPage).Name("admin.knowledge.knowledgeRetrieval")
	adminPages.GET("/knowledge/vectors", mw.PageAuthz("/admin/knowledge"), h.VectorsPage).Name("admin.knowledge.knowledgeVectors")
	adminPages.GET("/knowledge/search", mw.CasbinMiddlewareForPath("/admin/knowledge"), h.Search).Fragment().Name("admin.knowledge.knowledgeSearch")
	writes := adminPages.Scene("knowledge.write")
	writes.POST("/knowledge/documents/save", mw.CasbinMiddlewareForPath("/admin/knowledge/documents/save"), h.Import).Name("admin.knowledge.knowledgeDocumentsSave")
	writes.POST("/knowledge/documents/delete", mw.CasbinMiddlewareForPath("/admin/knowledge/documents/delete"), h.Delete).Name("admin.knowledge.knowledgeDocumentsDelete")
	writes.POST("/knowledge/platform/save", mw.CasbinMiddlewareForPath("/admin/knowledge/platform/save"), mw.CasbinMiddlewareForPathAs("/admin/knowledge", "GET"), h.ImportPlatform).Name("admin.knowledge.platformSave")
	writes.POST("/knowledge/platform/delete", mw.CasbinMiddlewareForPath("/admin/knowledge/platform/save"), mw.CasbinMiddlewareForPathAs("/admin/knowledge", "GET"), h.DeletePlatform).Name("admin.knowledge.platformDelete")
	writes.POST("/knowledge/spaces/save", mw.CasbinMiddlewareForPath("/admin/knowledge/spaces/save"), h.SaveSpace).Name("admin.knowledge.knowledgeSpacesSave")
	writes.POST("/knowledge/spaces/build", mw.CasbinMiddlewareForPath("/admin/knowledge/spaces/build"), h.BuildSpace).Name("admin.knowledge.knowledgeSpacesBuild")
	adminPages.JSON().GET("/knowledge/spaces/build/status", mw.CasbinMiddlewareForPath("/admin/knowledge"), h.BuildSpaceStatus).Name("admin.knowledge.knowledgeSpacesBuildStatus")
}
