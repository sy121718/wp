package blockservice

import (
	"context"

	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/logger"
)

// blockSourceSet 是「谁引用了我」的四条关系加嵌套块。
//
// 反向端口：各模块实现自己的读口，块模块只合并不判来源。
// BlockPagePort 是块模块所需的最小页面端口。
type BlockPagePort interface {
	CountBlockReference(ctx context.Context, blockID string) (int64, error)
	ListBlockSourceRefs(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error)
	ListStalePages(ctx context.Context, req *pagecontract.StalePageListReq) (res *pagecontract.StalePageListResp, err error)
}

type blockSourceSet struct {
	blocks        blockcontract.BlockService
	pages         BlockPagePort
	templates     contenttemplatecontract.ContentTemplateService
	presentations presentationcontract.PresentationService
	projects      projectcontract.ProjectService
}

// BlockReferenceSources 是块引用反查需要的跨模块读口。
type BlockReferenceSources struct {
	Pages         BlockPagePort
	Templates     contenttemplatecontract.ContentTemplateService
	Presentations presentationcontract.PresentationService
	Projects      projectcontract.ProjectService
}

// setReferenceSources 注入跨模块引用读口，并据此装配引用明细检查。
//
// 块删除保护必须覆盖主题槽位绑定、页面引用、内容模板引用、自动发布实例引用
// 与嵌套块；漏掉任一条，被引用的块会被删掉，线上页面直接塌成空洞。
func (s *Service) setReferenceSources(src BlockReferenceSources) {
	if s == nil {
		return
	}
	s.usages = func(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error) {
		return collectBlockReferenceUsages(ctx, blockID, blockSourceSet{
			blocks: s, pages: src.Pages, templates: src.Templates,
			presentations: src.Presentations, projects: src.Projects,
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
	sources := make([]refSource, 0, 4)
	if src.pages != nil {
		sources = append(sources, refSource{"page", func() ([]blockcontract.BlockUsage, error) {
			return src.pages.ListBlockSourceRefs(ctx, blockID)
		}})
	} else {
		logger.Scene("block").With("block_id", blockID).Warn("page 契约未装配：页面引用不参与块删除保护")
	}
	if src.templates != nil {
		sources = append(sources, refSource{"contenttemplate", func() ([]blockcontract.BlockUsage, error) {
			return src.templates.ListBlockSourceRefs(ctx, blockID)
		}})
	} else {
		logger.Scene("block").With("block_id", blockID).Warn("contenttemplate 契约未装配：内容模板引用不参与块删除保护")
	}
	if src.presentations != nil {
		sources = append(sources, refSource{"presentation", func() ([]blockcontract.BlockUsage, error) {
			return src.presentations.ListBlockSourceRefs(ctx, blockID)
		}})
	} else {
		logger.Scene("block").With("block_id", blockID).Warn("presentation 契约未装配：自动发布实例引用不参与块删除保护")
	}
	if src.blocks != nil {
		sources = append(sources, refSource{"block", func() ([]blockcontract.BlockUsage, error) {
			return src.blocks.ListBlockSourceRefs(ctx, blockID)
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
