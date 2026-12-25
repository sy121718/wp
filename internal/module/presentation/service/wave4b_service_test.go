package presentationservice

import (
	"context"
	"fmt"
	"testing"

	pipeline "go_wp/internal/builder/publish"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/i18n"
)

type spyDomainRoutes struct {
	pubcontract.PublicationService
	baseURLs []string
}

func (s *spyDomainRoutes) RefreshSiteFiles(_ context.Context, _, baseURL, _ string, _ []string, _, _, _, _ string) error {
	s.baseURLs = append(s.baseURLs, baseURL)
	return nil
}

func TestWave4BResolveRedirectTargetForOldPath(t *testing.T) {
	langs := []string{"zh-CN", "en-US"}

	allPrefix := pipeline.LangURLRuleOf(i18n.SiteLangURLModeAllPrefix, "zh-CN")
	gotZH := resolveRedirectTargetForOldPath(allPrefix, langs, "zh-CN", "/products/new", "/zh/products/old", map[string]string{
		"zh-CN": "/zh/products/new-zh",
		"en-US": "/en/products/new-en",
	})
	gotEN := resolveRedirectTargetForOldPath(allPrefix, langs, "zh-CN", "/products/new", "/en/products/old", map[string]string{
		"zh-CN": "/zh/products/new-zh",
		"en-US": "/en/products/new-en",
	})
	if gotZH != "/zh/products/new-zh" || gotEN != "/en/products/new-en" {
		t.Fatalf("all_prefix 重定向目标错误: zh=%q en=%q", gotZH, gotEN)
	}

	defPlain := pipeline.LangURLRuleOf(i18n.SiteLangURLModeDefaultPlain, "zh-CN")
	gotPlainEN := resolveRedirectTargetForOldPath(defPlain, langs, "zh-CN", "/products/new", "/en/products/old", nil)
	gotPlainZH := resolveRedirectTargetForOldPath(defPlain, langs, "zh-CN", "/products/new", "/products/old", nil)
	if gotPlainEN != "/en/products/new" || gotPlainZH != "/products/new" {
		t.Fatalf("default_plain 重定向目标错误: zh=%q en=%q", gotPlainZH, gotPlainEN)
	}
}

func TestWave4BScheduleSiteFilesRefreshUsesPerSitePrimaryDomain(t *testing.T) {
	routes := &spyDomainRoutes{}
	svc := &Service{
		project: stubSiteFilesProject{langs: []string{"zh-CN"}},
		routes:  routes,
		sites: stubSitesReader{sites: []projectcontract.SiteResp{
			{ID: "11111111-1111-1111-1111-111111111111", PrimaryDomain: "alpha.example.com"},
			{ID: "22222222-2222-2222-2222-222222222222", PrimaryDomain: "https://beta.example.com"},
		}},
	}
	svc.scheduleSiteFilesRefresh(context.Background(), "proj-1")
	if len(routes.baseURLs) != 2 || routes.baseURLs[0] != "https://alpha.example.com" || routes.baseURLs[1] != "https://beta.example.com" {
		t.Fatalf("未按站点 PrimaryDomain 刷新: %v", routes.baseURLs)
	}
}

type pagedWithdrawRoutes struct {
	pubcontract.PublicationService
	remaining int
	nextID    int
	batches   int
}

func (p *pagedWithdrawRoutes) ClaimPendingReceipts(_ context.Context, req *pubcontract.ReceiptsQueryReq) ([]pubcontract.PendingReceiptResp, error) {
	if p.remaining <= 0 {
		return nil, nil
	}
	p.batches++
	n := min(req.Limit, p.remaining)
	p.remaining -= n
	out := make([]pubcontract.PendingReceiptResp, 0, n)
	for i := 0; i < n; i++ {
		p.nextID++
		out = append(out, pubcontract.PendingReceiptResp{
			ID:                fmt.Sprintf("%d", p.nextID),
			SourceType:        pubcontract.ReceiptSourceProject,
			Action:            pubcontract.ReceiptActionWithdrawTarget,
			ProjectID:         "00000000-0000-0000-0000-000000000001",
			SiteID:            "11111111-1111-1111-1111-111111111111",
			BusinessCommitted: true,
			PathArtifacts:     map[string]pubcontract.ReceiptPathIdentity{"/__noop": {}},
		})
	}
	return out, nil
}

func (p *pagedWithdrawRoutes) CompletePublishReceipt(context.Context, string) error { return nil }

func TestWave4BConvergePendingWithdrawalsLoopsBeyondSingleBatch(t *testing.T) {
	routes := &pagedWithdrawRoutes{remaining: 25}
	svc := &PublishTargetService{routes: routes}
	done, err := svc.ConvergePendingWithdrawals(context.Background())
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if done != 25 || routes.batches != 2 {
		t.Fatalf("应分页收敛全部 25 条撤回回执: done=%d batches=%d", done, routes.batches)
	}
}
