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
	adminPages := p.AdminPages.Scene("knowledge")
	adminPages.GET("/knowledge", mw.PageAuthz("/admin/knowledge"), h.Page).Page("admin/knowledge/index.html").Name("admin.knowledge.knowledge")
	adminPages.GET("/knowledge/retrieval", mw.PageAuthz("/admin/knowledge"), h.RetrievalPage).Page("admin/knowledge/retrieval.html").Name("admin.knowledge.knowledgeRetrieval")
	adminPages.GET("/knowledge/vectors", mw.PageAuthz("/admin/knowledge"), h.VectorsPage).Page("admin/knowledge/vectors.html").Name("admin.knowledge.knowledgeVectors")
	adminPages.GET("/knowledge/search", mw.CasbinMiddlewareForPath("/admin/knowledge"), h.Search).Fragment("admin/knowledge/components/search.html").Name("admin.knowledge.knowledgeSearch")
	writes := adminPages.Group("").Scene("knowledge.write")
	writes.POST("/knowledge/documents/save", mw.CasbinMiddlewareForPath("/admin/knowledge/documents/save"), h.Import).Name("admin.knowledge.knowledgeDocumentsSave")
	writes.POST("/knowledge/documents/delete", mw.CasbinMiddlewareForPath("/admin/knowledge/documents/delete"), h.Delete).Name("admin.knowledge.knowledgeDocumentsDelete")
	writes.POST("/knowledge/spaces/save", mw.CasbinMiddlewareForPath("/admin/knowledge/spaces/save"), h.SaveSpace).Name("admin.knowledge.knowledgeSpacesSave")
	writes.POST("/knowledge/spaces/build", mw.CasbinMiddlewareForPath("/admin/knowledge/spaces/build"), h.BuildSpace).Name("admin.knowledge.knowledgeSpacesBuild")
	adminPages.Group("").JSON().GET("/knowledge/spaces/build/status", mw.CasbinMiddlewareForPath("/admin/knowledge"), h.BuildSpaceStatus).Name("admin.knowledge.knowledgeSpacesBuildStatus")
}
