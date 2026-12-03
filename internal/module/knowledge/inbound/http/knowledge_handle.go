package knowledgehttp

import (
	"github.com/gin-gonic/gin"

	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
)

// KnowledgeHandle 是知识库页面与接口。
type KnowledgeHandle struct {
	svc *knowledgeservice.Service
}

// NewKnowledgeHandle 构造知识库句柄。
func NewKnowledgeHandle(svc *knowledgeservice.Service) *KnowledgeHandle {
	return &KnowledgeHandle{svc: svc}
}

// Page 渲染知识库页。
func (h *KnowledgeHandle) Page(c *gin.Context) {
	query, err := binding.ParseQuery[knowledgedto.KnowledgePageQuery](c)
	if err != nil {
		view.FailParam(c, "knowledge")
		return
	}
	data, err := h.svc.Page(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "knowledge", err)
		return
	}
	view.RenderPage(c, "admin/knowledge/index.html", data)
}

// RetrievalPage 渲染检索测试页。
func (h *KnowledgeHandle) RetrievalPage(c *gin.Context) {
	query, err := binding.ParseQuery[knowledgedto.KnowledgePageQuery](c)
	if err != nil {
		view.FailParam(c, "knowledge")
		return
	}
	data, err := h.svc.RetrievalPage(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "knowledge", err)
		return
	}
	view.RenderPage(c, "admin/knowledge/retrieval.html", data)
}

// VectorsPage 渲染向量空间页。
func (h *KnowledgeHandle) VectorsPage(c *gin.Context) {
	query, err := binding.ParseQuery[knowledgedto.KnowledgePageQuery](c)
	if err != nil {
		view.FailParam(c, "knowledge")
		return
	}
	data, err := h.svc.VectorsPage(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "knowledge", err)
		return
	}
	view.RenderPage(c, "admin/knowledge/vectors.html", data)
}

// Import 导入或追加文档版本。
func (h *KnowledgeHandle) Import(c *gin.Context) {
	req, err := binding.ParseForm[knowledgedto.KnowledgeImportReq](c)
	if err != nil {
		view.FailParam(c, "knowledge.write")
		return
	}
	if err := h.svc.Import(c.Request.Context(), req); err != nil {
		view.FailScene(c, "knowledge.write", err)
		return
	}
	view.Success(c)
}

// Delete 软删除文档。
func (h *KnowledgeHandle) Delete(c *gin.Context) {
	req, err := binding.ParseForm[knowledgedto.KnowledgeDeleteReq](c)
	if err != nil {
		view.FailParam(c, "knowledge.write")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), req.Project, req.DocumentID); err != nil {
		view.FailScene(c, "knowledge.write", err)
		return
	}
	view.Success(c)
}

// Search 渲染知识检索结果片段。
func (h *KnowledgeHandle) Search(c *gin.Context) {
	query, err := binding.ParseQuery[knowledgedto.KnowledgeSearchQuery](c)
	if err != nil {
		view.FailParam(c, "knowledge")
		return
	}
	data, err := h.svc.SearchPage(c.Request.Context(), query.Project, query.Q, query.Mode)
	if err != nil {
		view.FailScene(c, "knowledge", err)
		return
	}
	view.RenderFragment(c, "admin/knowledge/components/search.html", data)
}

// SaveSpace 创建/更新向量空间。
func (h *KnowledgeHandle) SaveSpace(c *gin.Context) {
	req, err := binding.ParseForm[knowledgedto.EmbeddingSpaceSaveReq](c)
	if err != nil {
		view.FailParam(c, "knowledge.write")
		return
	}
	if err := h.svc.SaveSpace(c.Request.Context(), req); err != nil {
		view.FailScene(c, "knowledge.write", err)
		return
	}
	view.Success(c)
}

// BuildSpace 构建空间向量。
func (h *KnowledgeHandle) BuildSpace(c *gin.Context) {
	req, err := binding.ParseForm[knowledgedto.EmbeddingSpaceBuildReq](c)
	if err != nil {
		view.FailParam(c, "knowledge.write")
		return
	}
	if err := h.svc.BuildSpace(c.Request.Context(), req.Project, req.SpaceID); err != nil {
		view.FailScene(c, "knowledge.write", err)
		return
	}
	view.Success(c)
}
