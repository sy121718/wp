package pageservice

import (
	"context"
	"errors"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
)

// 块变更失效传播需要的三组能力。它们是反向端口：由页面、实例、项目模块实现，
// 传播方只持最小接口，既能在生产里把 Service 直接当实现传进来，也能在单测里
// 用 spy 验证「两条发布来源都收到变更」。
type blockThemeLookup interface {
	ListThemesByBlockID(ctx context.Context, blockID string) ([]projectcontract.ThemeResp, error)
}

type blockPageStale interface {
	MarkStaleForTheme(ctx context.Context, projectID, themeID string) ([]string, error)
	MarkStaleForBlock(ctx context.Context, blockID string) ([]string, error)
	RebuildStale(ctx context.Context, ids []string) error
}

type blockInstanceStale interface {
	publish.StaleRebuilder
	MarkStaleByDependency(ctx context.Context, kind, key string) ([]string, error)
}

// PropagateBlockStale 把一次全局块变更传导到页面与自动发布实例。
func (s *Service) PropagateBlockStale(ctx context.Context, blockID string) error {
	if s == nil {
		return nil
	}
	if s.project == nil {
		return errors.New("页面模块未装配项目契约：无法反查绑定块的主题")
	}
	if s.blockStaleInstances == nil {
		return errors.New("页面模块未装配自动发布实例契约：块变更无法传导到实例")
	}
	return propagateBlockStale(ctx, s.project, s, s.blockStaleInstances, blockID)
}

// propagateBlockStale 同时覆盖主题槽位、页面直接引用与实例依赖，回传标记与入队失败。
func propagateBlockStale(ctx context.Context, themes blockThemeLookup, pages blockPageStale,
	instances blockInstanceStale, blockID string) error {
	blockID = strings.TrimSpace(blockID)
	if blockID == "" {
		return nil
	}

	pageIDs := make([]string, 0, 8)
	bound, err := themes.ListThemesByBlockID(ctx, blockID)
	if err != nil {
		logger.Scene("block").With("block_id", blockID).Error(err, "反查绑定块的主题失败")
		return err
	}
	for _, t := range bound {
		ids, merr := pages.MarkStaleForTheme(ctx, t.ProjectID, t.ID)
		if merr != nil {
			logger.Scene("block").With("block_id", blockID).With("theme_id", t.ID).Error(merr, "标记页面待重建失败")
			return merr
		}
		pageIDs = append(pageIDs, ids...)
	}
	ids, err := pages.MarkStaleForBlock(ctx, blockID)
	if err != nil {
		logger.Scene("block").With("block_id", blockID).Error(err, "反查引用块页面标待重建失败")
		return err
	}
	pageIDs = append(pageIDs, ids...)

	dep := publish.BlockKey(blockID)
	instIDs, err := instances.MarkStaleByDependency(ctx, dep.Kind, dep.Key)
	if err != nil {
		logger.Scene("block").With("block_id", blockID).Error(err, "标记引用块的自动发布实例待重建失败")
		return err
	}

	return errors.Join(publish.RebuildBatch(ctx, pages, pageIDs), publish.RebuildBatch(ctx, instances, instIDs))
}
