package presentationcontract

import (
	"context"

	"gorm.io/gorm"
)

// TemplateRef 是展示实例或文档快照引用某个内容模板/版本的事务内事实。
type TemplateRef struct {
	TemplateID string
	EntityID   string
	Label      string
	Detail     string
}

// TemplateRefTxReader 在调用方事务内反查展示实例与文档快照对模板/版本的引用。
type TemplateRefTxReader interface {
	ListTemplateRefsTx(ctx context.Context, tx *gorm.DB, projectID string, templateIDs, versionIDs []string) ([]TemplateRef, error)
}

// ArtifactHashRefReader 查询尚未标记删除的 presentation_artifacts 仍在引用的内容对象哈希。
type ArtifactHashRefReader interface {
	ListReferencedArtifactHashesTx(ctx context.Context, tx *gorm.DB, hashes []string) ([]string, error)
	ListReferencedArtifactHashes(ctx context.Context, hashes []string) ([]string, error)
}
