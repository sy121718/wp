package presentationcontract

import (
	"context"

	"go_wp/pkg/publish"

	"gorm.io/gorm"
)

// PageLinkPeer 是 page 模块回接实例模块时需要的最小视图：
// 查询实例产物、传播区块变更并标记词条失效。
type PageLinkPeer interface {
	ListArtifactHashes(ctx context.Context) ([]string, error)

	MarkStaleByDependency(ctx context.Context, kind, key string) ([]string, error)
	publish.StaleRebuilder

	MarkStaleForI18n(ctx context.Context) error

	MarkStaleForI18nTx(ctx context.Context, tx *gorm.DB, projectID string) error

	// MarkStaleForI18nKeysTx 按真实命中的词条 key 精准失效（逐 key 依赖）。
	MarkStaleForI18nKeysTx(ctx context.Context, tx *gorm.DB, projectID string, keys []string) error
}

// PageLink 由 page 模块实现，presentation 模块在构造完成后调用，
// 把实例侧端口回接到 page，解决 page ↔ presentation 的构造环。
type PageLink func(PageLinkPeer)
