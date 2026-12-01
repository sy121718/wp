package knowledgehttp

import (
	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
)

// KnowledgeDeps 是知识库模块的依赖。
type KnowledgeDeps struct {
	Core *appcore.Core
}

// KnowledgeModule 是知识库装配结果。
type KnowledgeModule struct {
	Service *knowledgeservice.Service

	core *appcore.Core
}

// NewKnowledgeModule 构造知识库服务。
func NewKnowledgeModule(d KnowledgeDeps) *KnowledgeModule {
	return &KnowledgeModule{
		Service: knowledgeservice.New(d.Core.DB, d.Core.Projects),
		core:    d.Core,
	}
}

// SetAI 注入 embedding 端口。
func (m *KnowledgeModule) SetAI(ai knowledgeservice.EmbeddingAI) {
	if m != nil && m.Service != nil {
		m.Service.SetAI(ai)
	}
}

// Setup 挂载知识库页面与检索/导入入口。
func (m *KnowledgeModule) Setup() {
	if m == nil || m.Service == nil || m.core == nil || m.core.Platform == nil {
		return
	}
	p := m.core.Platform
	h := NewKnowledgeHandle(m.Service)
	p.AdminPages.GET("/knowledge", mw.PageAuthz("/admin/knowledge"), h.Page)
	p.AdminPages.GET("/knowledge/retrieval", mw.PageAuthz("/admin/knowledge"), h.RetrievalPage)
	p.AdminPages.GET("/knowledge/vectors", mw.PageAuthz("/admin/knowledge"), h.VectorsPage)
	p.AdminPages.GET("/knowledge/search", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/knowledge"), h.Search)
	p.AdminPages.POST("/knowledge/documents/save", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/knowledge/documents/save"), h.Import)
	p.AdminPages.POST("/knowledge/documents/delete", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/knowledge/documents/delete"), h.Delete)
	p.AdminPages.POST("/knowledge/spaces/save", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/knowledge/spaces/save"), h.SaveSpace)
	p.AdminPages.POST("/knowledge/spaces/build", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/knowledge/spaces/build"), h.BuildSpace)
}
