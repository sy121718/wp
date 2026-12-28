package aiservice

import (
	"context"
	"errors"
	"testing"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/web/actor"
)

type targetDirectory struct {
	aicontract.WorkbenchContextPort
	projects []aicontract.WorkbenchProject
	sites    []aicontract.WorkbenchSite
	err      error
	stale    bool
	fetched  int
}

func (p *targetDirectory) ListProjects(context.Context) ([]aicontract.WorkbenchProject, error) {
	return p.projects, p.err
}
func (p *targetDirectory) ListSites(_ context.Context, id string) ([]aicontract.WorkbenchSite, error) {
	var out []aicontract.WorkbenchSite
	for _, r := range p.sites {
		if r.ProjectID == id {
			out = append(out, r)
		}
	}
	return out, nil
}
func (p *targetDirectory) ActiveSiteNames([]string) []aicontract.WorkbenchSite { return p.sites }
func (p *targetDirectory) GetSite(_ context.Context, project, site string) (*aicontract.WorkbenchSite, error) {
	p.fetched++
	for _, r := range p.sites {
		if r.ProjectID == project && r.ID == site {
			if p.stale {
				r.Name = "新名称"
			}
			return &r, nil
		}
	}
	return nil, nil
}
func TestWorkbenchTargetResolution(t *testing.T) {
	d := &targetDirectory{projects: []aicontract.WorkbenchProject{{ID: "p", Name: "绿岛花园"}, {ID: "q", Name: "风林园艺"}}, sites: []aicontract.WorkbenchSite{
		{ProjectID: "p", ID: "default", Name: "绿岛花园"}, {ProjectID: "p", ID: "us", Name: "美国站"}, {ProjectID: "p", ID: "jp", Name: "日本站"}, {ProjectID: "q", ID: "de", Name: "德国站"}, {ProjectID: "hidden", ID: "x", Name: "隐藏花店"},
	}}
	access := WorkbenchAccess{Chat: true, ListProjects: true, ListSites: true}
	svc := &Service{pages: PageSources{Context: d, Access: func(int64) (WorkbenchAccess, error) { return access, nil }}}
	ctx := actor.WithActor(context.Background(), actor.Actor{ID: 9})
	for _, tc := range []struct {
		input, project, site, pid, sid string
		read, err                      bool
	}{
		{"帮我写一篇关于独立站的文章", "", "", "", "", false, false},
		{"分析电商网站的设计", "", "", "", "", false, false},
		{"分析绿岛花园销售额", "", "", "p", "", true, false},
		{"查询风林园艺德国站的销量", "", "", "q", "de", true, false},
		{"修改绿岛花园日本站的首页", "", "", "p", "jp", false, false},
		{"分析美国站的销量", "", "", "p", "us", true, false},
		{"修改德国站的首页", "p", "jp", "", "", false, true},
		{"修改美国站的首页", "p", "jp", "", "", false, true},
		{"分析绿岛花园和风林园艺", "", "", "", "", false, true},
		{"分析隐藏花店", "", "", "", "", false, false},
		{"请改写下列资料\n分析美国站的销量", "", "", "", "", false, false},
		{"请评估 https://example.org/绿岛花园", "", "", "", "", false, false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			out, err := svc.WorkbenchTarget(ctx, 9, &aidto.WorkbenchTargetReq{Input: tc.input, ProjectID: tc.project, SiteID: tc.site})
			if tc.err != (err != nil) || err == nil && (out.ProjectID != tc.pid || out.SiteID != tc.sid || tc.read != out.ReadOnly) {
				t.Fatalf("%+v %v", out, err)
			}
		})
	}
	if d.fetched != 1 {
		t.Fatalf("应只回查一次唯一候选，实际 %d", d.fetched)
	}
	if _, err := svc.WorkbenchInput(ctx, 9, &aidto.WorkbenchStreamReq{Input: "修改美国站的首页", ProjectID: "p", SiteID: "jp"}); err == nil {
		t.Fatal("未拒绝直接跨站发送")
	}
	q := &aidto.WorkbenchTargetReq{Input: "分析美国站的销售额"}
	d.stale = true
	if _, err := svc.WorkbenchTarget(ctx, 9, q); err == nil {
		t.Fatal("站点已改名仍信任目录快照")
	}
	d.stale = false
	d.sites = append(d.sites, aicontract.WorkbenchSite{ProjectID: "q", ID: "another", Name: "美国站"})
	if _, err := svc.WorkbenchTarget(ctx, 9, q); err == nil {
		t.Fatal("跨工程同名站点未澄清")
	}
	access.ListSites = false
	if _, err := svc.WorkbenchTarget(ctx, 9, q); err == nil {
		t.Fatal("撤权仍能识别站点")
	}
	d.err = errors.New("目录维护中")
	if _, err := svc.WorkbenchTarget(ctx, 9, q); !errors.Is(err, d.err) {
		t.Fatal("目录错误被吞掉", err)
	}
	if _, err := svc.WorkbenchTarget(ctx, 11, q); err == nil {
		t.Fatal("跨账号查询")
	}
}
