package knowledgehttp

import (
	knowledgeservice "go_wp/internal/module/knowledge/service"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
)

// KnowledgeDeps 是知识库模块的依赖。
type KnowledgeDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader
}

// KnowledgeModule 是知识库装配结果。
type KnowledgeModule struct {
	Service *knowledgeservice.Service

	platform *platform.Platform
}

// NewKnowledgeModule 构造知识库服务。
func NewKnowledgeModule(d KnowledgeDeps) *KnowledgeModule {
	return &KnowledgeModule{
		Service:  knowledgeservice.New(d.Platform.DB, d.Projects),
		platform: d.Platform,
	}
}

// SetAI 注入 embedding 端口（开发阶段不保留 setter：直接走 Service.Link）。
func (m *KnowledgeModule) SetAI(ai knowledgeservice.EmbeddingAI) {
	if m != nil && m.Service != nil {
		m.Service.Link(knowledgeservice.KnowledgeLinkDeps{AI: ai})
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
	p.AdminPages.GET("/knowledge", mw.PageAuthz("/admin/knowledge"), h.Page).Name("admin.knowledge.knowledge")
	p.AdminPages.GET("/knowledge/retrieval", mw.PageAuthz("/admin/knowledge"), h.RetrievalPage).Name("admin.knowledge.knowledgeRetrieval")
	p.AdminPages.GET("/knowledge/vectors", mw.PageAuthz("/admin/knowledge"), h.VectorsPage).Name("admin.knowledge.knowledgeVectors")
	p.AdminPages.Group("").Fragment().GET("/knowledge/search", mw.CasbinMiddlewareForPath("/admin/knowledge"), h.Search).Name("admin.knowledge.knowledgeSearch")
	p.AdminPages.Group("").Fragment().POST("/knowledge/documents/save", mw.CasbinMiddlewareForPath("/admin/knowledge/documents/save"), h.Import).Name("admin.knowledge.knowledgeDocumentsSave")
	p.AdminPages.Group("").Fragment().POST("/knowledge/documents/delete", mw.CasbinMiddlewareForPath("/admin/knowledge/documents/delete"), h.Delete).Name("admin.knowledge.knowledgeDocumentsDelete")
	p.AdminPages.Group("").Fragment().POST("/knowledge/spaces/save", mw.CasbinMiddlewareForPath("/admin/knowledge/spaces/save"), h.SaveSpace).Name("admin.knowledge.knowledgeSpacesSave")
	p.AdminPages.Group("").Fragment().POST("/knowledge/spaces/build", mw.CasbinMiddlewareForPath("/admin/knowledge/spaces/build"), h.BuildSpace).Name("admin.knowledge.knowledgeSpacesBuild")
	p.AdminPages.Group("").JSON().GET("/knowledge/spaces/build/status", mw.CasbinMiddlewareForPath("/admin/knowledge"), h.BuildSpaceStatus).Name("admin.knowledge.knowledgeSpacesBuildStatus")
}
