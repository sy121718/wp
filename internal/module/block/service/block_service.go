package blockservice

import (
	"context"
	"errors"

	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	blockcontract "go_wp/internal/module/block/contract"
	blockenums "go_wp/internal/module/block/enums"
	blockmodel "go_wp/internal/module/block/model"
	l10ncontract "go_wp/internal/module/l10n/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/task"
)

var _ blockcontract.BlockService = (*Service)(nil)

type Service struct {
	presetResolver    blockcontract.PresetResolver
	documentRecorders []blockcontract.DocumentRecorder
	model             *blockmodel.Model
	projects          projectcontract.ProjectReader

	propagate func(ctx context.Context, blockID string) error

	referenced func(ctx context.Context, blockID string) (bool, error)

	usages func(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error)

	enqueuer l10ncontract.PreTranslateEnqueuer
}

// enqueueAutoL10n 交异步预译派发，工程开关与限额在 l10n 服务内判定。
func (s *Service) enqueueAutoL10n(ctx context.Context, projectID, entityID string) {
	if s == nil || s.enqueuer == nil || projectID == "" || entityID == "" {
		return
	}
	// 正文转换在外层事务内创建区块。等关联一并提交，避免异步任务读取未提交的数据或复用已关闭的事务。
	if task.AfterCommit(ctx, func() {
		s.enqueuer.EnqueueAuto(context.Background(), projectID, l10n.EntityBlock, entityID)
	}) {
		return
	}
	s.enqueuer.EnqueueAuto(ctx, projectID, l10n.EntityBlock, entityID)
}

// NewService 交出区块服务：库表在内部组合，工程与受控预设解析器是构造实参。
// 失效传播与引用检查属跨模块端口，仍由应用启动层在页面模块就位后回填。
func NewService(db *gorm.DB, projects projectcontract.ProjectReader, presetResolver blockcontract.PresetResolver) *Service {
	return &Service{
		model:          blockmodel.NewBlockModel(db),
		projects:       projects,
		presetResolver: presetResolver,
	}
}

// RequireWiring 校验块模块的晚接端口是否接齐；由 block 模块入口在 Link 之后调用。
func (s *Service) RequireWiring() {
	if s.propagate == nil || (s.referenced == nil && s.usages == nil) {
		panic("block.Service: stale 传播器与引用检查器必须注入（block 模块入口调用 Link 后自检）")
	}
}

func (s *Service) projectIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.model == nil {
		return nil, blockcontract.ErrProjectRequired
	}

	if s.projects == nil {
		return nil, blockcontract.ErrProjectRequired
	}
	list, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list))
	for i := range list {
		if id := strings.TrimSpace(list[i].ID); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {

		return nil, blockcontract.ErrProjectRequired
	}
	return ids, nil
}

func (s *Service) locateBlockEntity(ctx context.Context, id string) (*blockmodel.BlockEntity, error) {
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return nil, err
	}
	projectID, err := s.model.LocateProjectID(ctx, id, ids)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, blockcontract.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	e, gerr := s.model.GetByID(ctx, id, projectID)
	if errors.Is(gerr, gorm.ErrRecordNotFound) {
		return nil, blockcontract.ErrNotFound
	}
	if gerr != nil {
		return nil, gerr
	}
	return e, nil
}

// BlockLinkDeps 是块模块的晚接依赖：失效传播与引用反查在 page/presentation 就位后一次传入。
type BlockLinkDeps struct {
	DocumentRecorders     []blockcontract.DocumentRecorder
	StalePropagator       func(ctx context.Context, blockID string) error
	ReferenceSources      *BlockReferenceSources
	ReferenceChecker      func(ctx context.Context, blockID string) (bool, error)
	ReferenceUsageChecker func(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error)
	L10nEnqueuer          l10ncontract.PreTranslateEnqueuer
}

// Link 接齐块模块的晚接端口；生产入口随后调用 RequireWiring 做启动自检。
func (s *Service) Link(d BlockLinkDeps) {
	if d.DocumentRecorders != nil {
		s.documentRecorders = d.DocumentRecorders
	}
	s.propagate = d.StalePropagator
	s.referenced = d.ReferenceChecker
	s.usages = d.ReferenceUsageChecker
	if s.usages == nil && d.ReferenceSources != nil {
		s.setReferenceSources(*d.ReferenceSources)
	}
	if d.L10nEnqueuer != nil {
		s.enqueuer = d.L10nEnqueuer
	}
}

func (s *Service) propagateStale(ctx context.Context, blockID, reuseMode string) error {
	if reuseMode == blockmodel.ReuseTemplate {
		return nil
	}
	var err error
	if s.propagate == nil {
		err = errors.New("未装配全局块变更传播服务")
	} else {
		err = s.propagate(ctx, blockID)
	}
	if err != nil {
		logger.Scene("block").With("block_id", blockID).Error(err, "区块变更已提交，关联内容重建调度失败")
		return blockenums.Err(blockenums.ErrBlockRefresh)
	}
	return nil
}

// blockRefStateTx 是删除与切换事务内的同工程块文档引用复核，仅读传入事务句柄 tx。
// 跨模块引用（页面 / 模板 / 主题）必须在加锁前于事务外通过 blockRefState 预查，
// 避免持锁事务内跨连接全库扇出引发连接池死锁。
//
// 失败一律按「被引用」处理，拒绝写入/删除。
func (s *Service) blockRefStateTx(ctx context.Context, tx *gorm.DB, projectID, blockID string) ([]blockcontract.BlockUsage, bool) {
	rows, err := s.model.ListBlockDocumentRefsTx(ctx, tx, projectID, blockID)
	if err != nil {
		logger.Scene("block").With("block_id", blockID).Error(err, "块文档引用检查失败，按被引用处理")
		return nil, true
	}
	var usages []blockcontract.BlockUsage
	for i := range rows {
		usages = append(usages, blockcontract.BlockUsage{
			Kind: blockcontract.UsageKindBlockDocument, ProjectID: projectID,
			EntityID: rows[i].ID, Label: rows[i].Name,
		})
	}
	return usages, len(usages) > 0
}

func (s *Service) blockRefState(ctx context.Context, blockID string) (usages []blockcontract.BlockUsage, referenced bool) {
	if s.usages != nil {
		list, err := s.usages(ctx, blockID)
		if err != nil {
			logger.Scene("block").With("block_id", blockID).Error(err, "块引用明细检查失败，按被引用处理")
			return nil, true
		}
		return list, len(list) > 0
	}
	if s.referenced != nil {
		ok, err := s.referenced(ctx, blockID)
		if err != nil {
			logger.Scene("block").With("block_id", blockID).Error(err, "块引用检查失败，按被引用处理")
			return nil, true
		}
		return nil, ok
	}
	return nil, true
}

func (s *Service) ListBlockSourceRefs(ctx context.Context, blockID string) (out []blockcontract.BlockUsage, err error) {
	blockID = strings.TrimSpace(blockID)
	if _, perr := uuid.Parse(blockID); perr != nil {
		return nil, nil
	}
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, projectID := range ids {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		rows, rerr := s.model.ListBlockDocumentRefs(ctx, projectID, blockID)
		if rerr != nil {
			return nil, rerr
		}
		for i := range rows {
			out = append(out, blockcontract.BlockUsage{
				Kind: blockcontract.UsageKindBlockDocument, ProjectID: projectID,
				EntityID: rows[i].ID, Label: rows[i].Name,
			})
		}
	}
	return out, nil
}
