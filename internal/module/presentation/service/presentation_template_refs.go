package presentationservice

import (
	"context"

	"gorm.io/gorm"

	presentationcontract "go_wp/internal/module/presentation/contract"
)

// ListTemplateRefsTx 在调用方事务内反查展示实例与文档快照对模板/版本的引用。
func (s *Service) ListTemplateRefsTx(ctx context.Context, tx *gorm.DB, projectID string, templateIDs, versionIDs []string) ([]presentationcontract.TemplateRef, error) {
	rows, err := s.m.ListTemplateRefsTx(ctx, tx, projectID, templateIDs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make([]presentationcontract.TemplateRef, 0, len(rows))
	for _, r := range rows {
		out = append(out, presentationcontract.TemplateRef{
			TemplateID: r.TemplateID,
			EntityID:   r.EntityID,
			Label:      r.Label,
			Detail:     r.Detail,
		})
	}
	return out, nil
}

// ListReferencedArtifactHashesTx 在调用方事务内复核展示产物 manifest->'files' 引用。
func (s *Service) ListReferencedArtifactHashesTx(ctx context.Context, tx *gorm.DB, hashes []string) ([]string, error) {
	return s.m.ListReferencedArtifactHashesTx(ctx, tx, hashes)
}

// ListReferencedArtifactHashes 查询尚未标记删除的展示产物仍在引用的内容对象哈希。
func (s *Service) ListReferencedArtifactHashes(ctx context.Context, hashes []string) ([]string, error) {
	return s.m.ListReferencedArtifactHashes(ctx, hashes)
}

var (
	_ presentationcontract.TemplateRefTxReader   = (*Service)(nil)
	_ presentationcontract.ArtifactHashRefReader = (*Service)(nil)
)
