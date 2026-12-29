package knowledgehttp

import (
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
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
func (h *KnowledgeHandle) Page(c *web.Ctx) (any, error) {
	query, err := binding.Query[knowledgedto.KnowledgePageQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.Page(c.Context(), query.Project)
}

// RetrievalPage 渲染检索测试页。
func (h *KnowledgeHandle) RetrievalPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[knowledgedto.KnowledgePageQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.RetrievalPage(c.Context(), query.Project)
}

// VectorsPage 渲染向量空间页。
func (h *KnowledgeHandle) VectorsPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[knowledgedto.KnowledgePageQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.VectorsPage(c.Context(), query.Project, view.CanAccess(c, "/admin/knowledge/spaces/save", "POST"))
}

// Import 导入或追加文档版本。
func (h *KnowledgeHandle) Import(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.KnowledgeImportReq](c)
	if err != nil {
		return err
	}

	return h.svc.Import(c.Context(), req)
}

// Delete 软删除文档。
func (h *KnowledgeHandle) Delete(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.KnowledgeDeleteReq](c)
	if err != nil {
		return err
	}

	return h.svc.Delete(c.Context(), req.Project, req.DocumentID)
}

// ImportPlatform 独立受权的平台资料导入。
func (h *KnowledgeHandle) ImportPlatform(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.KnowledgeImportReq](c)
	if err != nil {
		return err
	}
	return h.svc.ImportPlatform(c.Context(), req)
}

// DeletePlatform 撤下平台资料。
func (h *KnowledgeHandle) DeletePlatform(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.KnowledgeDeleteReq](c)
	if err != nil {
		return err
	}
	return h.svc.DeletePlatform(c.Context(), req.Project, req.DocumentID)
}

// Search 渲染知识检索结果片段。
func (h *KnowledgeHandle) Search(c *web.Ctx) (any, error) {
	query, err := binding.Query[knowledgedto.KnowledgeSearchQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.SearchPage(c.Context(), query.Project, query.Q, query.Mode)
}

// SaveSpace 创建/更新向量空间。
func (h *KnowledgeHandle) SaveSpace(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.EmbeddingSpaceSaveReq](c)
	if err != nil {
		return err
	}

	return h.svc.SaveSpace(c.Context(), req)
}

// BuildSpace 将向量空间构建请求事务性入队到 sys_jobs（立即返回，不占用后台写请求等待外部 Embed）。
func (h *KnowledgeHandle) BuildSpace(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.EmbeddingSpaceBuildReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.EnqueueBuildSpace(c.Context(), req.Project, req.SpaceID)
	return err
}

// BuildSpaceStatus 查询指定工程向量空间的构建状态与最近持久任务记录。
func (h *KnowledgeHandle) BuildSpaceStatus(c *web.Ctx) (any, error) {
	req, err := binding.Query[knowledgedto.EmbeddingSpaceBuildReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.BuildSpaceStatus(c.Context(), req.Project, req.SpaceID)
}
