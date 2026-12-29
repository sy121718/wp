package templates

import (
	"strings"
	"testing"

	skilldto "go_wp/internal/module/skill/dto"
)

func TestNativeSkillAccessAndEvidenceFields(t *testing.T) {
	for _, grant := range []string{"read", "run", "toggle", "all"} {
		canRun, canToggle := grant == "run" || grant == "all", grant == "toggle" || grant == "all"
		data := adminShellData()
		data["Selected"] = "p1"
		data["Projects"] = []skilldto.ProjectOption{{ID: "p1", Name: "品牌官网"}}
		data["Skills"] = []skilldto.SkillRow{{Key: "content_auditor", Name: "内容审核", Enabled: true}, {Key: "seo_keyword_research", Name: "关键词研究", Enabled: false}}
		data["Runs"] = []skilldto.SkillRunRow{}
		data["canAccess"] = func(path string, method ...string) bool {
			switch path {
			case "/admin/ai/skills/toggle":
				return canToggle
			case "/admin/ai/skills/run":
				return canRun
			case "/api/ai/chat":
				return grant == "all"
			default:
				return true
			}
		}
		out, err := render(t, newAdminTestSet(), "admin/ai/skills", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{`data-skill-run`, `name="params"`, `data-skill-pick="content_auditor"`, `data-skill-group="metrics"`, `data-skill-group="sources"`, `data-skill-group="pages"`, `data-skill-group="serp"`, `data-skill-guide="on_page_seo_checker"`, `data-skill-guide="page_design"`, `data-skill-field="text"`} {
			if strings.Contains(out, marker) != canRun {
				t.Errorf("角色 %s 技能运行权限异常 %q", grant, marker)
			}
		}
		if !strings.Contains(out, "品牌官网") || !strings.Contains(out, "关键词研究") || strings.Contains(out, `data-skill-pick="seo_keyword_research"`) {
			t.Fatalf("角色 %s 工程或未启用状态异常", grant)
		}
		if strings.Contains(out, `data-repo-import`) != canToggle || strings.Contains(out, `action="/admin/ai/skills/toggle"`) != canToggle || strings.Contains(out, "data-skill-chat") != (grant == "all") {
			t.Errorf("角色 %s 管理或模型入口权限异常", grant)
		}
	}
}

func TestNativeSkillReportAndSearchResults(t *testing.T) {
	for _, hasReport := range []bool{false, true} {
		data := adminShellData()
		data["Skill"] = "content_auditor"
		data["Hits"] = []skilldto.SkillHitRow{{Title: "已发布手册", Snippet: "引用片段"}}
		if hasReport {
			data["Report"] = &skilldto.SkillReport{Summary: "只读结论", Findings: []skilldto.SkillFinding{{Title: "事实缺口", Detail: "正文说明", Evidence: []string{"证据一"}, Line: 3, URL: "https://example.org", Action: "核查后修改"}}, Outline: []string{"提纲一"}, Draft: "<script>alert(3)</script>", Limitations: []string{"缺少查询样本"}}
		} else {
			data["Report"] = (*skilldto.SkillReport)(nil)
		}
		out, err := render(t, newAdminTestSet(), "admin/ai/components/skill_result", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"只读结论", "事实缺口", "正文说明", "证据一", "原文行号", "https://example.org", "核查后修改", "提纲一", "缺少查询样本", "&lt;script&gt;"} {
			if strings.Contains(out, marker) != hasReport {
				t.Errorf("报告=%v，期望标记 %q", hasReport, marker)
			}
		}
		if strings.Contains(out, "已发布手册") == hasReport || strings.Contains(out, "table-wrap") == hasReport || strings.Contains(out, "<script>alert(3)</script>") {
			t.Fatal("引用或不可信内容转义异常")
		}
	}
}

func TestRepositoryPreviewEscapeAndHistory(t *testing.T) {
	for _, lang := range []string{"zh-CN", "en-US"} {
		data := reviewBaseData(lang)
		data["canAccess"] = func(string, ...string) bool { return true }
		data["Selected"] = "p1"
		data["Projects"] = []skilldto.ProjectOption{{ID: "p1", Name: "实验工程"}}
		data["Runs"] = []skilldto.SkillRunRow{}
		data["Skills"] = []skilldto.SkillRow{{Key: "repo_111111111111111111111111", Name: "界面设计", Repository: "org/design", Entry: "skills/ui/SKILL.md", Offline: true, Generation: "latest", History: []skilldto.RepositoryHistory{{Version: "old", Hash: "past"}}}}
		out, err := render(t, reviewSet(t), "admin/ai/skills.html", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"data-repo-import", "data-repo-update", `action="/admin/ai/skills/restore" data-write-reload`, `data-write-target="result" data-write-swap="innerHTML"`, `name="generation" value="latest"`, `name="version" value="old"`} {
			if !strings.Contains(out, want) {
				t.Error(lang, want)
			}
		}
		data["Project"] = "p1"
		data["Skill"] = "repo_111111111111111111111111"
		data["Name"] = "UI"
		data["Description"] = "Preview"
		data["Offline"] = true
		data["Entry"] = "skills/ui/SKILL.md"
		data["Repository"] = "org/design"
		data["Version"] = "check"
		data["Hash"] = "abc"
		data["Revision"] = "version"
		data["Files"] = 1
		data["Records"] = 1
		data["Omitted"] = 1
		data["Unsupported"] = []string{"scripts/example.py"}
		data["Samples"] = []skilldto.SkillFinding{{Detail: "<script>unsafe</script>", Evidence: []string{"sample.csv#4"}}}
		out, err = render(t, reviewSet(t), "admin/ai/components/skill_preview.html", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"scripts/example.py", "sample.csv#4", "&lt;script&gt;", `action="/admin/ai/skills/install" data-write-reload`, `data-write-target="result" data-write-swap="innerHTML"`, `name="version" value="check"`} {
			if !strings.Contains(out, want) {
				t.Error(lang, want)
			}
		}
		for _, denied := range []string{"/admin/ai/skills/toggle", "/admin/ai/skills", "/api/project/list"} {
			data["canAccess"] = func(path string, method ...string) bool {
				if path == "/admin/ai/skills/install" {
					// 安装路由同时要求技能启停和列表读取。
					return len(method) == 1 && method[0] == "POST" && denied != "/admin/ai/skills/toggle" && denied != "/admin/ai/skills"
				}
				return path != denied
			}
			locked, err := render(t, reviewSet(t), "admin/ai/components/skill_preview.html", data)
			if err != nil || strings.Contains(locked, `action="/admin/ai/skills/install"`) {
				t.Error("撤权后仍有确认入口", denied, err)
			}
		}
		if strings.Contains(out, "<script>unsafe") {
			t.Fatal("预览包含原始脚本")
		}
		data["canAccess"] = func(path string, _ ...string) bool { return path != "/api/project/list" }
		data["Project"], data["Selected"], data["Projects"] = "", "", []skilldto.ProjectOption{}
		personal, err := render(t, reviewSet(t), "admin/ai/skills.html", data)
		if err != nil || strings.Contains(personal, `id="skill-project"`) || !strings.Contains(personal, "data-repo-import") || !strings.Contains(personal, "data-skill-run") {
			t.Fatal("个人空间不应要求工程列表权限", lang, err)
		}
		preview, err := render(t, reviewSet(t), "admin/ai/components/skill_preview.html", data)
		if err != nil || !strings.Contains(preview, `action="/admin/ai/skills/install"`) {
			t.Fatal("个人预览缺少确认入口", lang, err)
		}
	}
}
