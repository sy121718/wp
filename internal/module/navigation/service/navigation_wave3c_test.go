package navigationservice

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	blockcontract "go_wp/internal/module/block/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationmodel "go_wp/internal/module/navigation/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
)

type stubBlockReader struct {
	blockcontract.BlockReader
	resp *blockcontract.BlockResp
	err  error
}

func (s *stubBlockReader) Detail(context.Context, *blockcontract.DetailReq) (*blockcontract.BlockResp, error) {
	return s.resp, s.err
}

// BUG-077：buildNode 遇异常环必须终止，不得栈溢出。
func TestBuildNodeTerminatesOnCycle(t *testing.T) {
	aID, bID := uuid.NewString(), uuid.NewString()
	a := &navigationmodel.NavigationEntity{ID: aID, Title: "A", Path: "/a", ParentID: &bID}
	b := &navigationmodel.NavigationEntity{ID: bID, Title: "B", Path: "/b", ParentID: &aID}
	children := map[string][]*navigationmodel.NavigationEntity{
		aID: {b},
		bID: {a},
	}
	root := buildNode(a, children, map[string]bool{})
	if root == nil || len(root.Children) != 1 || len(root.Children[0].Children) != 0 {
		t.Fatalf("环节点应安全截断: %+v", root)
	}
}

// BUG-080：panelBlockId 必须校验 UUID、工程归属及 global 复用模式。
func TestValidatePanelBlock(t *testing.T) {
	projA, projB := uuid.NewString(), uuid.NewString()
	blkID := uuid.NewString()
	ctx := context.Background()

	svc := &Service{blocks: &stubBlockReader{resp: &blockcontract.BlockResp{ID: blkID, ProjectID: projA, ReuseMode: "global"}}}
	id := blkID
	if err := svc.validatePanelBlock(ctx, projA, &id); err != nil {
		t.Fatalf("同工程 global 块应通过: %v", err)
	}

	bad := "not-a-uuid"
	if err := svc.validatePanelBlock(ctx, projA, &bad); err == nil {
		t.Fatal("非法 UUID 必须拒绝")
	}

	svcCross := &Service{blocks: &stubBlockReader{resp: &blockcontract.BlockResp{ID: blkID, ProjectID: projB, ReuseMode: "global"}}}
	if err := svcCross.validatePanelBlock(ctx, projA, &id); err == nil {
		t.Fatal("跨工程块必须拒绝")
	}

	svcTpl := &Service{blocks: &stubBlockReader{resp: &blockcontract.BlockResp{ID: blkID, ProjectID: projA, ReuseMode: "template"}}}
	if err := svcTpl.validatePanelBlock(ctx, projA, &id); err == nil {
		t.Fatal("template 复用模式块必须拒绝")
	}

	svcErr := &Service{blocks: &stubBlockReader{err: errors.New("not found")}}
	if err := svcErr.validatePanelBlock(ctx, projA, &id); err == nil {
		t.Fatal("不存在的块必须拒绝")
	}
}

// BUG-291：畸形 UUID 在触库前必须直接返回 400。
func TestNavigationUUIDPreValidationReturns400(t *testing.T) {
	ctx := context.Background()
	svc := &Service{}
	assert400 := func(name string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s 应拒绝非法 UUID", name)
		}
		if status, ok := facing.StatusOf(err); !ok || status != http.StatusBadRequest {
			t.Fatalf("%s status=%d ok=%v err=%v, want 400", name, status, ok, err)
		}
	}

	_, err := svc.Get(ctx, &navigationdto.GetReq{ID: "bad"})
	assert400("Get", err)
	_, err = svc.List(ctx, &navigationdto.ListReq{ProjectID: "bad"})
	assert400("List.ProjectID", err)
	_, err = svc.List(ctx, &navigationdto.ListReq{ProjectID: uuid.NewString(), SiteID: "bad"})
	assert400("List.SiteID", err)
	_, err = svc.Create(ctx, &navigationdto.CreateReq{ProjectID: "bad", Title: "t", Path: "/t", Kind: "header"})
	assert400("Create.ProjectID", err)
	_, err = svc.Update(ctx, &navigationdto.UpdateReq{ID: "bad"})
	assert400("Update.ID", err)
	_, err = svc.SwapMove(ctx, &navigationdto.SwapMoveReq{ID: "bad", Dir: "up"})
	assert400("SwapMove.ID", err)
	_, err = svc.AddSources(ctx, &navigationdto.AddSourceReq{ProjectID: "bad", Kind: "header", SourceType: "page", IDs: []string{uuid.NewString()}})
	assert400("AddSources.ProjectID", err)
}

// BUG-293：同级排序冲突判定与 parentId 等价判断。
func TestHasSiblingSortOrderAndSameParent(t *testing.T) {
	p1 := uuid.NewString()
	p2 := uuid.NewString()
	rows := []*navigationmodel.NavigationEntity{
		{ID: "a", ParentID: nil, SortOrder: 1},
		{ID: "b", ParentID: &p1, SortOrder: 2},
		{ID: "c", ParentID: &p2, SortOrder: 2},
	}
	if !hasSiblingSortOrder(rows, nil, 1, "") {
		t.Fatal("根节点 sort_order=1 应检出冲突")
	}
	if hasSiblingSortOrder(rows, nil, 1, "a") {
		t.Fatal("排除自身后不应冲突")
	}
	if hasSiblingSortOrder(rows, &p1, 1, "") {
		t.Fatal("不同父级下不应冲突")
	}
	if !sameParentPtr(nil, new(string)) {
		t.Fatal("nil 与空串应视作同一顶层父级")
	}
}

type failingNavigationSites struct {
	projectcontract.SiteReader
	err   error
	calls int
}

func (s *failingNavigationSites) GetDefaultSite(context.Context, string) (*projectcontract.SiteResp, error) {
	s.calls++
	return nil, s.err
}
func (s *failingNavigationSites) GetSite(context.Context, string, string) (*projectcontract.SiteResp, error) {
	return nil, s.err
}
func TestNavigationSiteReadFailureStopsTreeAndWrite(t *testing.T) {
	sites := &failingNavigationSites{err: errors.New("站点读取异常")}
	service := &Service{sites: sites}
	project := uuid.NewString()
	if _, err := service.Tree(t.Context(), project, kindHeader); !errors.Is(err, sites.err) || sites.calls != 1 {
		t.Fatalf("站点读取异常不应退回全工程，调用 %d 次，错误 %v", sites.calls, err)
	}
	for _, siteID := range []string{"", uuid.NewString()} {
		if _, err := service.validateSiteOwnership(t.Context(), project, siteID); !errors.Is(err, sites.err) {
			t.Errorf("校验站点时应保留读取错误 %v", err)
		}
	}
	sites.err = nil
	if _, err := service.Tree(t.Context(), project, kindHeader); err == nil {
		t.Fatal("默认站点空结果不应退回全工程")
	}
}

func TestMenuEditSite(t *testing.T) {
	sites := []projectcontract.SiteResp{{ID: "foreign", ProjectID: "q"}, {ID: "a", ProjectID: "p"}, {ID: "b", ProjectID: "p"}}
	for _, tc := range []struct{ owner, query, want string }{{"a", "b", "a"}, {"", "b", "b"}, {"", "foreign", ""}, {"", "missing", ""}} {
		id, site := EditSite("p", tc.owner, tc.query, sites)
		if id != tc.want || (site == nil) != (tc.want == "") || site != nil && site.ID != id {
			t.Errorf("菜单站点 %+v 得到 %q %+v", tc, id, site)
		}
	}
}
