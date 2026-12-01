package contenttemplateservice

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"strings"

	"gorm.io/gorm"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/utils"
)

const systemCreator = "00000000-0000-0000-0000-000000000000"

// ImpactPageReader 是内容模板影响面反查所需的最小页面读口。
type ImpactPageReader interface {
	pagecontract.PageDependencyLookup
	ListDrafts(ctx context.Context) (res []pagecontract.PageDraftResp, err error)
}

type Service struct {
	m        *contenttemplatemodel.Model
	project  projectcontract.ProjectReader
	registry core.EntitySourceRegistry

	invalidator DependencyInvalidator

	// 影响面反查的两个跨模块读口；都未装配时 Impact 回答「不可用」。
	impactPages     ImpactPageReader
	impactInstances presentationcontract.TemplateImpactReader

	// refs 是删除事务内的引用反查端口；未装配时删除 fail-closed。
	refs contenttemplatecontract.TemplateReferenceTxReader
}

// NewService 交出内容模板服务：库表在内部组合，工程与实体源注册表是构造实参；
// 失效扇出与影响面读口属于跨模块端口，仍由应用启动层回填。
func NewService(db *gorm.DB, project projectcontract.ProjectReader,
	registry core.EntitySourceRegistry) *Service {
	return &Service{m: contenttemplatemodel.NewModel(db), project: project, registry: registry}
}

type DependencyInvalidator interface {
	Invalidate(ctx context.Context, kind, key string)
}

// ContentTemplateLinkDeps 是内容模板的晚接依赖：失效扇出与影响面反查读口。
type ContentTemplateLinkDeps struct {
	Invalidator DependencyInvalidator
	Pages       ImpactPageReader
	Instances   presentationcontract.TemplateImpactReader
}

// Link 接齐内容模板的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d ContentTemplateLinkDeps) {
	if s == nil {
		return
	}
	if d.Invalidator != nil {
		s.invalidator = d.Invalidator
	}
	if d.Pages != nil {
		s.impactPages = d.Pages
	}
	if d.Instances != nil {
		s.impactInstances = d.Instances
	}
}

func (s *Service) notifyTemplateChanged(ctx context.Context, templateID string) {
	if s == nil || s.invalidator == nil || strings.TrimSpace(templateID) == "" {
		return
	}
	k := publish.ContentTemplateKey(templateID)
	s.invalidator.Invalidate(ctx, k.Kind, k.Key)
}

func (s *Service) validEntityType(entityType string) bool {
	if contenttemplatemodel.IsStructureTemplateType(entityType) {
		return true
	}
	switch strings.TrimSpace(entityType) {
	case contenttemplatemodel.EntityTypeCommerce, contenttemplatemodel.EntityTypeSystem:
		return true
	}
	return s.registry != nil && s.registry.IsValidType(entityType)
}

var _ contenttemplatecontract.ContentTemplateService = (*Service)(nil)

func structureSlotLabel(slot string) string {
	switch slot {
	case builder.SlotHeader:
		return "页眉"
	case builder.SlotFooter:
		return "页脚"
	case "announcement":
		return "公告条"
	case "popup":
		return "弹窗"
	default:
		return "结构槽位 " + slot
	}
}

func toResp(e *contenttemplatemodel.TemplateEntity) *contenttemplatedto.TemplateResp {
	cond := e.Conditions
	if len(cond) == 0 {
		cond = json.RawMessage(`{}`)
	}
	return &contenttemplatedto.TemplateResp{
		ID:            e.ID,
		Name:          e.Name,
		EntityType:    e.EntityType,
		TemplateRole:  e.TemplateRole,
		IsDefault:     e.IsDefault,
		Conditions:    cond,
		Priority:      e.Priority,
		DraftVersion:  e.DraftVersion,
		DraftDocument: e.DraftDocument,
		UpdatedAt:     utils.NewJSONTime(e.UpdatedAt),
	}
}

func (s *Service) fanoutProjectIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.project == nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrProjectRequired)
	}
	list, err := s.project.List(ctx)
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
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrProjectRequired)
	}
	return ids, nil
}

func (s *Service) locateTemplate(ctx context.Context, id string) (*contenttemplatemodel.TemplateEntity, error) {
	ids, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	var lastErr error = gorm.ErrRecordNotFound
	for _, projectID := range ids {
		if ctx.Err() != nil {
			break
		}
		e, gerr := s.m.Get(ctx, projectID, id)
		if gerr == nil {
			return e, nil
		}
		lastErr = gerr
		if !errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, gerr
		}
	}
	return nil, lastErr
}

func (s *Service) resolveProjectID(ctx context.Context, explicit string) (string, error) {
	if s == nil || s.project == nil {
		return "", contenttemplateenums.Err(contenttemplateenums.ErrProjectRequired)
	}
	return s.project.ResolveProjectID(ctx, explicit)
}
