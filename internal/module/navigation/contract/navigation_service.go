package navigationcontract

import (
	"context"

	navigationdto "go_wp/internal/module/navigation/dto"
)

// SourceRef 是待解析的导航来源引用键。
type SourceRef struct {
	Type string
	ID   string
}

// ResolvedSource 是导航来源解析后的展示事实（标题与链接）。
type ResolvedSource struct {
	Title string
	URL   string
}

// EntitySourceReader 批量回填指定 ID，无 ID 时按来源约定给出有界候选集。
type EntitySourceReader interface {
	NavigationOptions(ctx context.Context, projectID, entityType string, ids []string) ([]SourceCandidate, error)
}

// EntitySource 将导航来源类型、发布实体类型和只读端口绑定，由组合根按展示顺序登记。
type EntitySource struct {
	Type       string
	EntityType string
	Title      string
	Reader     EntitySourceReader
}

type SourceResolver interface {
	ResolveSource(ctx context.Context, projectID, sourceType, sourceID string) (title, url string, err error)

	// ResolveSources 按来源类型分组一次性批量解析导航树中引用的全部来源（消除逐节点 N+1）。
	ResolveSources(ctx context.Context, projectID string, refs []SourceRef) (map[SourceRef]ResolvedSource, error)

	Candidates(ctx context.Context, projectID string) (groups []SourceGroup, err error)
}

type SourceGroup struct {
	Type string

	Title string

	Items []SourceCandidate
}

// SourceCandidate 是来源候选的契约类型。
//
// 字段真源在 dto（同一模块的视图事实），契约只做类型别名：改 dto 自动透传，
// 不复制结构体、不做逐字段转换。
type SourceCandidate = navigationdto.NavigationSourceItem

// NavigationNode 是菜单树的契约类型：构建期解析菜单只需要这份只读视图事实。
type NavigationNode = navigationdto.NavigationNode

type (
	CreateReq      = navigationdto.CreateReq
	ListReq        = navigationdto.ListReq
	NavigationResp = navigationdto.NavigationResp
)

// Picker 提供选择器列出菜单与新建菜单所需的最小能力。
type Picker interface {
	List(ctx context.Context, req *ListReq) (list []*NavigationResp, err error)
	Create(ctx context.Context, req *CreateReq) (res *NavigationResp, err error)
}

type NavigationService interface {
	Picker

	Update(ctx context.Context, req *navigationdto.UpdateReq) (res *navigationdto.NavigationResp, err error)

	Get(ctx context.Context, req *navigationdto.GetReq) (res *navigationdto.NavigationResp, err error)

	Tree(ctx context.Context, projectID, kind string) (nodes []*navigationdto.NavigationNode, err error)

	TreeByID(ctx context.Context, projectID, navigationID string) (nodes []*navigationdto.NavigationNode, err error)

	SourceGroups(ctx context.Context, projectID string) (groups []SourceGroup, err error)

	SwapMove(ctx context.Context, req *navigationdto.SwapMoveReq) (res *navigationdto.SwapMoveResp, err error)

	Delete(ctx context.Context, req *navigationdto.DeleteReq) (err error)

	// BulkDelete 在一个事务里删除多个导航项：任一失败整批回滚。
	BulkDelete(ctx context.Context, req *navigationdto.BulkDeleteReq) error

	// AddSources 从来源候选批量加入菜单：候选规则、校验与写入同一事务，任一失败整批回滚。
	AddSources(ctx context.Context, req *navigationdto.AddSourceReq) (added int, err error)

	Render(ctx context.Context, projectID, kind string) (html string, err error)
}
