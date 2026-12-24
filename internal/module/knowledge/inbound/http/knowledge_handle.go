package knowledgehttp

import (
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	"go_wp/pkg/binding"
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

	ctx := c.Request().Context()

	data, err := h.svc.Page(ctx, query.Project)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// RetrievalPage 渲染检索测试页。
func (h *KnowledgeHandle) RetrievalPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[knowledgedto.KnowledgePageQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.RetrievalPage(ctx, query.Project)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// VectorsPage 渲染向量空间页。
func (h *KnowledgeHandle) VectorsPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[knowledgedto.KnowledgePageQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.VectorsPage(ctx, query.Project)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// Import 导入或追加文档版本。
func (h *KnowledgeHandle) Import(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.KnowledgeImportReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.Import(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// Delete 软删除文档。
func (h *KnowledgeHandle) Delete(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.KnowledgeDeleteReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.Delete(ctx, req.Project, req.DocumentID)
	if err != nil {
		return err
	}

	return nil
}

// Search 渲染知识检索结果片段。
func (h *KnowledgeHandle) Search(c *web.Ctx) (any, error) {
	query, err := binding.Query[knowledgedto.KnowledgeSearchQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.SearchPage(ctx, query.Project, query.Q, query.Mode)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// SaveSpace 创建/更新向量空间。
func (h *KnowledgeHandle) SaveSpace(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.EmbeddingSpaceSaveReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.SaveSpace(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// BuildSpace 将向量空间构建请求事务性入队到 sys_jobs（立即返回，不占用后台写请求等待外部 Embed）。
func (h *KnowledgeHandle) BuildSpace(c *web.Ctx) error {
	req, err := binding.Form[knowledgedto.EmbeddingSpaceBuildReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	_, err = h.svc.EnqueueBuildSpace(ctx, req.Project, req.SpaceID)
	if err != nil {
		return err
	}

	return nil
}

// BuildSpaceStatus 查询指定工程向量空间的构建状态与最近持久任务记录。
func (h *KnowledgeHandle) BuildSpaceStatus(c *web.Ctx) (any, error) {
	req, err := binding.Query[knowledgedto.EmbeddingSpaceBuildReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	job, err := h.svc.BuildSpaceStatus(ctx, req.Project, req.SpaceID)
	if err != nil {
		return nil, err
	}

	return job, nil
}
