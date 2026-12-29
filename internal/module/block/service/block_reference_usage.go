package blockservice

import (
	"context"

	blockcontract "go_wp/internal/module/block/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/logger"
)

// blockSourceSet 是「谁引用了我」的多来源只读反查集合与嵌套块。
//
// 反向端口：各模块实现自己的只读反查口并在组合根登记，块模块只合并不依赖来源模块包（AGENTS.md 不变量 9）。
type blockSourceSet struct {
	listBlockRefs func(context.Context, string) ([]blockcontract.BlockUsage, error)
	projects      projectcontract.ProjectReader
	providers     []blockcontract.NamedUsageProvider
}

// BlockReferenceSources 是块引用反查需要的跨模块只读登记口。
type BlockReferenceSources struct {
	Projects  projectcontract.ProjectReader
	Providers []blockcontract.NamedUsageProvider
}

// setReferenceSources 注入跨模块引用读口，并据此装配引用明细检查。
//
// 块删除保护必须覆盖主题槽位绑定、已登记的页面/模板/实例引用来源
// 与嵌套块；漏掉任一条，被引用的块会被删掉，线上页面直接塌成空洞。
func (s *Service) setReferenceSources(src BlockReferenceSources) {
	if s == nil {
		return
	}
	s.usages = func(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error) {
		return collectBlockReferenceUsages(ctx, blockID, blockSourceSet{
			listBlockRefs: s.ListBlockSourceRefs, projects: src.Projects, providers: src.Providers,
		})
	}
}

// collectBlockReferenceUsages 汇总一个块的全部引用；任一来源失败即整体失败，
// 由调用方按「被引用」处理（fail-closed）。
func collectBlockReferenceUsages(ctx context.Context, blockID string, src blockSourceSet) ([]blockcontract.BlockUsage, error) {
	var out []blockcontract.BlockUsage

	if src.projects != nil {
		themes, err := src.projects.ListThemesByBlockID(ctx, blockID)
		if err != nil {
			logger.Scene("block").With("block_id", blockID).Error(err, "反查绑定块的主题失败")
			return nil, err
		}
		for _, t := range themes {
			out = append(out, blockcontract.BlockUsage{
				Kind: blockcontract.UsageKindThemeSlot, EntityID: t.ID, Label: t.Name,
			})
		}
	} else {
		logger.Scene("block").With("block_id", blockID).Warn("project 契约未装配：主题槽位引用不参与块删除保护")
	}

	type refSource struct {
		name string
		list func() ([]blockcontract.BlockUsage, error)
	}
	sources := make([]refSource, 0, len(src.providers)+1)
	for _, p := range src.providers {
		provider := p.Provider
		if provider == nil {
			logger.Scene("block").With("block_id", blockID).With("source", p.Name).Warn("引用反查端口未装配：不参与块删除保护")
			continue
		}
		sources = append(sources, refSource{p.Name, func() ([]blockcontract.BlockUsage, error) {
			return provider.ListBlockSourceRefs(ctx, blockID)
		}})
	}
	if src.listBlockRefs != nil {
		sources = append(sources, refSource{"block", func() ([]blockcontract.BlockUsage, error) {
			return src.listBlockRefs(ctx, blockID)
		}})
	} else {
		logger.Scene("block").With("block_id", blockID).Warn("block 契约未装配：嵌套块引用不参与块删除保护")
	}
	for _, one := range sources {
		usages, err := one.list()
		if err != nil {
			logger.Scene("block").With("block_id", blockID).With("source", one.name).Error(err, "反查块引用失败")
			return nil, err
		}
		out = append(out, usages...)
	}
	return out, nil
}
