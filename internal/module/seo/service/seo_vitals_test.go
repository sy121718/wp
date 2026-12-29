package seoservice

import (
	"context"
	"errors"
	"testing"

	analyticscontract "go_wp/internal/module/analytics/contract"
	projectcontract "go_wp/internal/module/project/contract"
	seodto "go_wp/internal/module/seo/dto"
)

type vitalsDirectory struct {
	projectcontract.SiteReader
	project, site string
	calls         int
	readErr       error
}

func (d *vitalsDirectory) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: d.project}}, nil
}
func (d *vitalsDirectory) ListSites(_ context.Context, project string) ([]projectcontract.SiteResp, error) {
	if project != d.project {
		return nil, errors.New("越界读取站点")
	}
	return []projectcontract.SiteResp{{ProjectID: d.project, ID: d.site}}, nil
}
func (d *vitalsDirectory) Summary(_ context.Context, req *analyticscontract.SummaryReq) (*analyticscontract.SummaryResp, error) {
	d.calls++
	if !req.VitalsOnly || req.ProjectID != d.project || req.SiteID != d.site || req.VitalsDevice != "mobile" || req.VitalsPath != "/news" {
		return nil, errors.New("性能查询范围有误")
	}
	if d.readErr != nil {
		return nil, d.readErr
	}
	return &analyticscontract.SummaryResp{Vitals: analyticscontract.VitalsSummary{Days: 28, Device: req.VitalsDevice, Path: req.VitalsPath}}, nil
}

func TestTrafficVitalsRequiresSelectedProjectAndSite(t *testing.T) {
	d := &vitalsDirectory{project: "faaa2402-472b-4c3b-8a25-cacb66f9b011", site: "9b0a4e53-411a-4cc9-950f-5d13c60175db"}
	s := &Service{projects: d, sites: d, analytics: d}
	q := seodto.TrafficQuery{Project: d.project, SiteID: d.site, View: "vitals", Device: "mobile", Path: "/news", Days: 7}
	other := "3ca249b1-dbc9-4ec9-abc7-ae998a428d3d"
	for _, pair := range [][2]string{{other, d.site}, {d.project, other}} {
		bad := q
		bad.Project, bad.SiteID = pair[0], pair[1]
		if _, err := s.TrafficPage(t.Context(), &bad); err == nil || d.calls != 0 {
			t.Fatal("越界查询不应回退到全工程")
		}
	}
	got, err := s.TrafficPage(t.Context(), &q)
	if err != nil || d.calls != 1 || got.ViewMode != "vitals" || got.Vitals.Days != 28 || got.Vitals.Path != "/news" || got.Vitals.Device != "mobile" || got.KPI != nil || got.Trend != nil {
		t.Fatalf("独立访客性能报告结果不符 %+v %v", got, err)
	}
	d.readErr = errors.New("性能聚合失败")
	if _, err = s.TrafficPage(t.Context(), &q); !errors.Is(err, d.readErr) {
		t.Fatalf("查询失败不能显示空状态 %v", err)
	}
}
