package feature

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	skillcontract "go_wp/internal/module/skill/contract"
	skilldto "go_wp/internal/module/skill/dto"
	skillmodel "go_wp/internal/module/skill/model"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func TestNativeAnalysisSnapshots(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	a, b := uuid.NewString(), uuid.NewString()
	seedProject(t, db, a, "工程 A")
	seedProject(t, db, b, "工程 B")
	ctx := context.Background()
	svc := skillservice.New(db, nil, nil)
	for range 2 {
		if err := svc.EnsureBuiltins(ctx); err != nil {
			t.Fatal(err)
		}
	}
	version := func(key string) string {
		if key == "page_design" {
			return "2.1.0"
		}
		return "2.0.0"
	}
	var versions int64
	if err := db.Table("skill_versions").Where("version IN ?", []string{"2.0.0", "2.1.0"}).Count(&versions).Error; err != nil || versions != 7 {
		t.Fatalf("版本数 %d %v", versions, err)
	}
	p, err := svc.Page(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]string{
		"page_design": "heading", "on_page_seo_checker": "checklist",
		"seo_keyword_research": "intent", "seo_content_gap": "update", "content_brief_writer": "brief", "content_auditor": "absolute", "seo_serp_geo_analyzer": "format",
	}
	for _, row := range p.Skills {
		if keys[row.Key] != "" && (!row.Enabled || row.Version != version(row.Key)) {
			t.Fatalf("默认绑定或版本错误 %+v", row)
		}
	}
	status := func(err error, want int) {
		t.Helper()
		if code, _ := facing.StatusOf(err); code != want {
			t.Fatalf("应返回 %d，实际 %v", want, err)
		}
	}
	const body = "保证速度提升 99%。"
	input := skilldto.AnalysisInput{
		Query: "审查这份内部材料", Text: body, Keywords: []string{"咖啡机怎么选", "咖啡机如何选"},
		Pages:   []skilldto.AnalysisPage{{URL: "/guide", Title: "咖啡机怎么选"}},
		Sources: []skilldto.AnalysisSource{{Title: "内部手册", Excerpt: "咖啡机配有可拆卸水箱。"}},
		SERP:    []skilldto.AnalysisSample{{Title: "咖啡机评测", URL: "https://example.org/guide/filter"}},
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range keys {
		t.Run(key, func(t *testing.T) {
			toggle := &skilldto.SkillToggleReq{Project: a, Skill: key, Enabled: "false"}
			if err := svc.Toggle(ctx, toggle); err != nil {
				t.Fatal(err)
			}
			if err := svc.EnsureBuiltins(ctx); err != nil {
				t.Fatal(err)
			}
			req := skillcontract.RunRequest{ProjectID: a, SkillKey: key, ActorID: 11, Params: string(raw)}
			_, err := svc.RunForJob(ctx, req)
			status(err, 409)
			other, err := svc.Run(ctx, &skilldto.SkillRunReq{Project: b, Skill: key, Params: "如何选购咖啡机"}, 12)
			if err != nil || other.Report == nil || len(other.Report.Findings) == 0 || len(other.Hits) > 0 {
				t.Fatalf("纯文本运行失败 %+v %v", other, err)
			}
			toggle.Enabled = "true"
			if err = svc.Toggle(ctx, toggle); err != nil {
				t.Fatal(err)
			}
			job, err := svc.RunForJob(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			var result skilldto.SkillRunResp
			if err = json.Unmarshal(job.Result, &result); err != nil || result.RunID != job.RunID || result.Status != "completed" || len(result.Hits) != 0 || result.Report == nil || result.Report.Kind != key || len(result.Report.Findings) == 0 || result.Report.Findings[0].Kind != want {
				t.Fatalf("产物错误 %s %v", job.Result, err)
			}
			var row skillmodel.Run
			if err = rls.InProjectScope(ctx, db, a, func(tx *gorm.DB) error { return tx.Where("id=? AND project_id=?", job.RunID, a).Take(&row).Error }); err != nil {
				t.Fatal(err)
			}
			if row.SkillVersion != version(key) || row.Status != "completed" || row.FinishedAt == nil || len(row.ParamsHash) != 64 || !bytes.Contains(row.Result, []byte("reportSHA256")) || !bytes.Contains(row.Evidence, []byte("actor")) {
				t.Fatalf("快照缺失 %+v", row)
			}
			for _, secret := range []string{"内部材料", "咖啡机", "内部手册", "example.org", body} {
				if strings.Contains(string(row.Result)+string(row.Params)+string(row.Evidence), secret) {
					t.Fatal("快照泄漏原文", secret)
				}
			}
			if key == "content_auditor" && !bytes.Contains(row.Evidence, []byte(fmt.Sprintf("%x", sha256.Sum256([]byte(body))))) {
				t.Fatal("审核没有绑定正文")
			}
		})
	}
	for _, bad := range []string{"", `{"query":" "}`, `{"query":"a","pages":[{"url":"//evil","title":"b"}]}`, `{"query":"x","market":3}`} {
		_, err = svc.Run(ctx, &skilldto.SkillRunReq{Project: a, Skill: "seo_content_gap", Params: bad}, 1)
		status(err, 400)
	}
	_, err = svc.Run(ctx, &skilldto.SkillRunReq{Project: a, Skill: "not_registered", Params: "test"}, 1)
	status(err, 404)
	for _, id := range []string{a, b} {
		page, err := svc.Page(ctx, id)
		if err != nil || len(page.Runs) != 7 {
			t.Fatalf("工程隔离、失败前置或快照数量异常 %+v %v", page, err)
		}
	}
}

func TestNativeSkillSearchFailurePrivacy(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	id := uuid.NewString()
	seedProject(t, db, id, "技能隐私")
	ctx := context.Background()
	svc := skillservice.New(db, nil, nil)
	if err := svc.EnsureBuiltins(ctx); err != nil {
		t.Fatal(err)
	}
	if err := svc.Toggle(ctx, &skilldto.SkillToggleReq{Project: id, Skill: "knowledge_search", Enabled: "true"}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Run(ctx, &skilldto.SkillRunReq{Project: id, Skill: "knowledge_search", Params: `{"query":"敏感的内部搜索词"}`}, 5)
	if status, _ := facing.StatusOf(err); status != 503 {
		t.Fatalf("依赖缺失应返回 503，实际 %v", err)
	}
	var row skillmodel.Run
	if err = rls.InProjectScope(ctx, db, id, func(tx *gorm.DB) error { return tx.Where("project_id = ?", id).Take(&row).Error }); err != nil {
		t.Fatal(err)
	}
	if row.Status != "failed" || row.FinishedAt == nil || strings.Contains(string(row.Params)+string(row.Result)+string(row.Evidence)+row.Error, "内部搜索词") {
		t.Fatalf("失败快照异常 %+v", row)
	}
}
