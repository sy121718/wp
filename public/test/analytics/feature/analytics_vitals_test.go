package feature

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticshttp "go_wp/internal/module/analytics/http"
	analyticsmodel "go_wp/internal/module/analytics/model"
	analyticsservice "go_wp/internal/module/analytics/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func vitalForm(id, seq int, path string) url.Values {
	return url.Values{"kind": {"vitals"}, "viewId": {fmt.Sprintf("%032x", id)}, "seq": {fmt.Sprint(seq)}, "path": {path}}
}

func TestAnalyticsVitals(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	project, other := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, project, "性能测试")
	support.SeedProjectRow(t, db, other, "性能隔离")
	site, otherSite := support.SeedDefaultSiteRow(t, db, project), support.SeedDefaultSiteRow(t, db, other)
	second := uuid.NewString()
	if err := db.Table("sites").Create(map[string]any{"id": second, "project_id": project, "code": "second", "name": "第二站点"}).Error; err != nil {
		t.Fatal(err)
	}
	svc := analyticsservice.NewService(db, projectservice.NewService(db), testPepper)
	t.Cleanup(func() {
		if err := svc.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	f := &analyticsFixture{db: db, svc: svc, projectID: project, siteID: site}
	post := func(pid, sid string, v url.Values, ua string) {
		t.Helper()
		rec := f.postCollectWithScope(t, pid, sid, v, ua)
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("采集响应异常 %d %q %v", rec.Code, rec.Body.String(), rec.Header())
		}
	}
	summary := func(pid, sid, device, path string) analyticsdto.VitalsSummary {
		t.Helper()
		res, err := svc.Summary(ctx, &analyticsdto.SummaryReq{ProjectID: pid, SiteID: sid, VitalsOnly: true, VitalsDevice: device, VitalsPath: path, From: "不应走流量统计"})
		if err != nil {
			t.Fatal(err)
		}
		if res.Total != 0 || res.Vitals.Days != 28 {
			t.Fatalf("统计窗口异常 %+v", res)
		}
		return res.Vitals
	}
	for _, bad := range []url.Values{
		{"kind": {"unknown"}, "path": {"/bad"}},
		{"kind": {""}, "path": {"/bad"}},
		{"kind": {"vitals", "vitals"}, "path": {"/bad"}},
		{"Kind": {"vitals"}, "path": {"/bad"}},
		{"lcp": {"123"}, "path": {"/bad"}},
		vitalForm(10, 1, "/bad"),
	} {
		post(project, site, bad, testUA)
	}
	bad := vitalForm(11, 1, "/bad")
	bad.Set("lcp", "300")
	bad.Set("cls", "")
	post(project, site, bad, testUA)
	bad.Del("cls")
	post(project, site, bad, testUA+" Googlebot/2.1")
	post(project, site, bad, "")
	post("", "", bad, testUA)
	bad.Add("lcp", "500")
	post(project, site, bad, testUA)
	bad.Set("lcp", "500")
	bad.Set("visitor", strings.Repeat("a", 64<<10))
	post(project, site, bad, testUA)
	if v := summary(project, site, "", ""); len(v.Devices)+len(v.Paths) != 0 {
		t.Fatalf("非法上报入库 %+v", v)
	}

	post(project, site, url.Values{"path": {"/pv"}}, testUA)
	first := vitalForm(1, 1, "/shop?key=private#frag")
	first.Set("projectId", other)
	first.Set("siteId", otherSite)
	first.Set("session", "private")
	first.Set("visitor", "private")
	first.Set("lcp", "100")
	post(project, site, first, testUA)
	next := vitalForm(1, 3, "/shop")
	next.Set("cls", "0.25")
	post(project, site, next, testUA)
	next.Set("cls", "10")
	post(project, site, next, testUA)
	next.Set("seq", "2")
	post(project, site, next, testUA)
	v := summary(project, site, "", "")
	if len(v.Paths) != 1 || v.Paths[0].Path != "/shop" || v.Paths[0].Samples != 1 || v.Paths[0].CLS.P75 != 0.25 || v.Paths[0].LCP.P75 != 100 || v.Paths[0].INP.Samples != 0 {
		t.Fatalf("同批去重或去敏异常 %+v", v)
	}
	next.Set("seq", "4")
	next.Set("cls", "0")
	post(project, site, next, testUA)
	if err := svc.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	next.Set("seq", "3")
	next.Set("cls", "20")
	post(project, site, next, testUA)
	next.Set("seq", "5")
	next.Set("path", "/tamper")
	post(project, site, next, testUA)
	v = summary(project, site, "", "")
	if len(v.Paths) != 1 || v.Paths[0].Path != "/shop" || v.Paths[0].CLS.Samples != 1 || v.Paths[0].CLS.P75 != 0 || v.Paths[0].LCP.P75 != 100 {
		t.Fatalf("跨批去重或零值更新异常 %+v", v)
	}
	// 数据库已有 seq=4，旧序号的 CLS 不得借较新但缺 CLS 的快照覆盖它。
	stale := vitalForm(1, 2, "/shop")
	stale.Set("cls", "42")
	post(project, site, stale, testUA)
	fresh := vitalForm(1, 6, "/shop")
	fresh.Set("lcp", "101")
	post(project, site, fresh, testUA)
	v = summary(project, site, "", "")
	if len(v.Paths) != 1 || v.Paths[0].CLS.P75 != 0 || v.Paths[0].LCP.P75 != 101 {
		t.Fatalf("旧序号指标混入更新快照 %+v", v)
	}
	for i, value := range []string{"2000", "2500", "5000"} {
		form := vitalForm(i+2, 1, "/shop")
		form.Set("lcp", value)
		form.Set("inp", "500")
		post(project, site, form, testUA)
	}
	form := vitalForm(5, 1, "/shop")
	form.Set("cls", "0.250001")
	post(project, site, form, "Mozilla/5.0 (iPhone) AppleWebKit/605.1.15 Mobile")
	form = vitalForm(6, 1, "/a_b")
	form.Set("inp", "0")
	post(project, site, form, "Mozilla/5.0 (iPad) AppleWebKit/605.1.15")
	post(project, second, first, testUA)
	post(other, otherSite, first, testUA)
	v = summary(project, site, "", "")
	if len(v.Devices) != 3 || len(v.Paths) != 3 || v.Paths[0].Device != "desktop" || v.Paths[0].Path != "/shop" || v.Paths[0].Samples != 4 {
		t.Fatalf("设备与路径分组错误 %+v", v)
	}
	d, m, tab := v.Devices[0], v.Devices[1], v.Devices[2]
	if d.Device != "desktop" || d.Samples != 4 || d.LCP.Samples != 4 || d.LCP.P75 != 2500 || d.LCP.Rating != "good" || d.INP.Samples != 3 || d.INP.P75 != 500 || d.INP.Rating != "needs-improvement" || d.CLS.Samples != 1 || d.CLS.Rating != "good" {
		t.Fatalf("P75 或分指标样本错误 %+v", d)
	}
	if m.Device != "mobile" || m.CLS.Rating != "poor" || m.INP != (analyticsdto.VitalsMetric{}) || m.LCP != (analyticsdto.VitalsMetric{}) || tab.Device != "tablet" || tab.CLS != (analyticsdto.VitalsMetric{}) || tab.INP.Rating != "good" {
		t.Fatalf("缺失指标或设备分类错误 %+v %+v", m, tab)
	}
	for _, tc := range []struct {
		pid, sid string
		samples  int64
	}{{project, second, 1}, {other, otherSite, 1}, {project, "", 5}, {other, site, 0}} {
		group := summary(tc.pid, tc.sid, "desktop", "")
		if tc.samples == 0 && len(group.Paths) != 0 || tc.samples > 0 && (len(group.Paths) != 1 || group.Paths[0].Samples != tc.samples) {
			t.Fatalf("工程或站点范围错误 %+v %+v", tc, group)
		}
	}
	v = summary(project, site, " mobile ", " hop ")
	if len(v.Devices) != 3 || len(v.Paths) != 1 || v.Device != "mobile" || v.Path != "hop" || v.Paths[0].Device != "mobile" {
		t.Fatalf("筛选错误 %+v", v)
	}
	v = summary(project, site, "", "_")
	if len(v.Paths) != 1 || v.Paths[0].Path != "/a_b" {
		t.Fatalf("路径应按字面量检索 %+v", v)
	}
	if _, err := svc.Summary(ctx, &analyticsdto.SummaryReq{ProjectID: project, VitalsOnly: true, VitalsDevice: "any"}); !errors.Is(err, analyticsservice.ErrInvalidParam) {
		t.Fatalf("设备非法应报参数错误 %v", err)
	}
	router := web.New(nil)
	router.Scene("analytics").JSON().GET(summaryPath, analyticshttp.NewHandle(svc, nil).Summary)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, summaryPath+"?projectId="+project+"&VitalsOnly=true&vitalsOnly=true&vitalsDevice=bad", nil))
	var resp struct {
		Data analyticsdto.SummaryResp `json:"data"`
	}
	if err := jsonx.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != 200 || resp.Data.Total != 1 || strings.Contains(strings.ToLower(rec.Body.String()), "vitals") {
		t.Fatalf("性能打点污染 PV 或公开了内部筛选 %v %d %s", err, rec.Code, rec.Body.String())
	}

	for id := 20; id < 43; id++ {
		form := vitalForm(id, 1, fmt.Sprintf("/rank/%d", id))
		form.Set("inp", "1")
		post(project, site, form, testUA)
	}
	if rank := summary(project, site, "", "/rank/").Paths; len(rank) != 20 || rank[0].Path != "/rank/20" || rank[19].Path != "/rank/39" {
		t.Fatalf("排行限额或排序错误 %+v", rank)
	}
	from, err := time.Parse(time.DateOnly, v.From)
	if err != nil {
		t.Fatal(err)
	}
	if from.AddDate(0, 0, 27).Format(time.DateOnly) != v.To {
		t.Fatalf("不满28天 %s %s", v.From, v.To)
	}
	for path, at := range map[string]time.Time{"/rank/20": from.Add(-time.Second), "/rank/21": from} {
		if err := db.Model(&analyticsmodel.PageVitalEntity{}).Where("project_id = ? AND path = ?", project, path).Update("create_time", at).Error; err != nil {
			t.Fatal(err)
		}
	}
	if rank := summary(project, site, "", "/rank/2").Paths; len(rank) != 9 || rank[0].Path != "/rank/21" {
		t.Fatalf("窗口边界错误 %+v", rank)
	}
	if err := db.Table("projects").Where("id = ?", project).Update("analytics_retention_days", 0).Error; err != nil {
		t.Fatal(err)
	}
	// 第二工程只有性能快照，没有 PV 或日汇总。清理任务重跑也应得到相同结果。
	if err := db.Model(&analyticsmodel.PageVitalEntity{}).Where("project_id = ?", other).Update("create_time", from.Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := svc.PurgeExpiredViews(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var n int64
	if err := db.Model(&analyticsmodel.PageVitalEntity{}).Where("project_id = ?", other).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("无 PV 工程清理失败 %v 余下 %d", err, n)
	}
	var remaining []string
	if err := db.Model(&analyticsmodel.PageVitalEntity{}).Where("project_id = ? AND path IN ?", project, []string{"/rank/20", "/rank/21"}).Pluck("path", &remaining).Error; err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 || remaining[0] != "/rank/21" {
		t.Fatalf("清理边界错误 %v", remaining)
	}
}

// 故意让一个站点外键未就绪，检验读请求感知写入失败，恢复后只回放失败的性能子批。
func TestAnalyticsVitalsFlushFailure(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	project, later := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, project, "性能排空测试")
	site := support.SeedDefaultSiteRow(t, db, project)
	svc := analyticsservice.NewService(db, projectservice.NewService(db), testPepper)
	t.Cleanup(func() {
		if err := svc.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	f := &analyticsFixture{db: db, svc: svc, projectID: project, siteID: site}
	if rec := f.postCollect(t, url.Values{"path": {"/pv"}}, testUA); rec.Code != 204 {
		t.Fatal(rec.Code)
	}
	v := vitalForm(90, 1, "/vitals")
	v.Set("lcp", "200")
	if rec := f.postCollectWithScope(t, project, later, v, testUA); rec.Code != 204 {
		t.Fatal(rec.Code)
	}
	query := &analyticsdto.SummaryReq{ProjectID: project, VitalsOnly: true}
	if res, err := svc.Summary(ctx, query); err == nil || res != nil {
		t.Fatalf("排空失败不应返回空报表 %+v %v", res, err)
	}
	if err := db.Table("sites").Create(map[string]any{"id": later, "project_id": project, "code": "later", "name": "延迟站点"}).Error; err != nil {
		t.Fatal(err)
	}
	res, err := svc.Summary(ctx, query)
	if err != nil || len(res.Vitals.Paths) != 1 || res.Vitals.Paths[0].Samples != 1 {
		t.Fatalf("性能回放失败 %+v %v", res, err)
	}
	var views int64
	if err := db.Model(&analyticsmodel.PageViewEntity{}).Where("project_id = ?", project).Count(&views).Error; err != nil || views != 1 {
		t.Fatalf("PV 不应重复 %d %v", views, err)
	}
}
