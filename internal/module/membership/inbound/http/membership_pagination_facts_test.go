package membershiphttp

import (
	"context"
	"errors"
	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

type mbPagProjects struct {
	items []projectcontract.ProjectResp
	err   error
}

func (s mbPagProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return s.items, s.err
}

type tierDrawerService struct {
	membershipcontract.MembershipService
	calls int
}

func (s *tierDrawerService) GetTier(_ context.Context, req *membershipdto.GetTierReq) (*membershipdto.TierResp, error) {
	s.calls++
	if req.ProjectID != "p-1" || req.TierID != 7 {
		return nil, errors.New("工程或等级参数错误")
	}
	return &membershipdto.TierResp{ID: 7, Name: "白银会员"}, nil
}

func TestMembershipTierEditDrawerQueriesOneTier(t *testing.T) {
	svc := &tierDrawerService{}
	handle := NewHandle(svc, mbPagProjects{items: []projectcontract.ProjectResp{{ID: "p-1", Name: "演示站"}}})
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	const path = "/admin/membership/tiers/edit"
	engine.Scene(membershipErrScene).GET(path, handle.MembershipTierEditDrawer).Fragment()
	if err := engine.Group(path).BindViews(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query  string
		status int
	}{{"", 400}, {"&edit=0", 400}, {"&edit=abc", 400}, {"&edit=-2", 400}, {"&edit=7", 200}} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?project=p-1"+tc.query, nil))
		if rec.Code != tc.status || tc.status == 200 && !strings.Contains(rec.Body.String(), "白银会员") {
			t.Errorf("编辑 %q 状态 %d，期望 %d", tc.query, rec.Code, tc.status)
		}
	}
	if svc.calls != 1 {
		t.Fatalf("等级详情查询次数 %d，期望 1", svc.calls)
	}
}
