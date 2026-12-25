package templates

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestPaginationPartialNoArithmeticOrKeyLeak 守片段边界：
//   - 模板不做窗口算术（窗口在 pkg/pagination），也不持有旧 map 键（.["t"] / .["req_path"]）；
//   - 取词走执行期 t；不靠调用点传取词函数。
func TestPaginationPartialNoArithmeticOrKeyLeak(t *testing.T) {
	src := stripJetComments(layeredTemplateSource(t, "admin/partials/pagination.html"))
	for _, banned := range []string{"pageNumbers", "n-prev", "prev = n", "pg.Page +", "pg.Page -", `.["t"]`, `.["req_path"]`, "pager(.Pagination)", ".Pagination"} {
		if strings.Contains(src, banned) {
			t.Fatalf("片段里仍出现 %q：入参应是 PaginationProps，窗口来自业务层，路径由模板声明，取词用执行期 t", banned)
		}
	}
	for _, want := range []string{"pg.Items", "it.Gap", "it.Current", "pg.PrevPage", "pg.NextPage", "queryURL"} {
		if !strings.Contains(src, want) {
			t.Fatalf("片段缺少 %q：应直接消费派生视图的槽位与链接", want)
		}
	}
}

// TestComponentPropsCallSitesAreExplicit 扫全部真实调用点：
//   - badge / taskBadge 走全局短标签（不再保留 include "...partials/badge.html" / task_status_badge.html）；
//   - 分页统一通过 x-pagination 显式绑定分页结果和请求地址；
//   - 不允许回流 map("tone"…)、map("t"…) 或裸 include。
//
// 数量下限按全仓实测（badge ≥190、pagination ≥33）；只增不减是本轮之后的常态，
// 因此断言「至少」，并把两种片段各自统计，避免一处改名把另一处带过。
func TestComponentPropsCallSitesAreExplicit(t *testing.T) {
	files := adminTemplateFiles(t)
	if len(files) == 0 {
		t.Fatal("没扫到后台模板 —— 判据成了空转")
	}
	badgeShort := regexp.MustCompile(`\bbadge\(`)
	taskBadgeShort := regexp.MustCompile(`\btaskBadge\(`)
	aiJobBadgeShort := regexp.MustCompile(`\baiJobBadge\(`)
	severityBadgeShort := regexp.MustCompile(`\bseverityBadge\(`)
	paginationTag := regexp.MustCompile(`<nav\b[^>]*\sx-pagination(?:\s[^>]*)?>`)
	var badgeCalls, pagCalls int
	var bad []string
	for _, f := range files {
		src := stripJetComments(readFileString(t, f))
		for _, call := range paginationTag.FindAllString(src, -1) {
			pagCalls++
			if !strings.Contains(call, ":page=") || !strings.Contains(call, ":path=") {
				bad = append(bad, f+": "+call)
			}
		}
		for _, tag := range scanTemplateTags(src) {
			switch {
			case strings.Contains(tag, "partials/badge.html"),
				strings.Contains(tag, "partials/task_status_badge.html"),
				strings.Contains(tag, "partials/ai_job_badge.html"),
				strings.Contains(tag, "partials/severity_badge.html"):
				bad = append(bad, f+"（请改用 {{badge(...)}} / {{taskBadge(...)}} / {{aiJobBadge(...)}} / {{severityBadge(...)}}）: "+tag)
			case badgeShort.MatchString(tag),
				taskBadgeShort.MatchString(tag),
				aiJobBadgeShort.MatchString(tag),
				severityBadgeShort.MatchString(tag):
				badgeCalls++
			case strings.Contains(tag, "partials/pagination.html"):
				bad = append(bad, f+"（请改用 x-pagination）: "+tag)
			}
			if strings.Contains(tag, `map("tone"`) {
				bad = append(bad, f+"（badge 仍用 map 传参）: "+tag)
			}
			if strings.Contains(tag, "partials/pagination.html") && strings.Contains(tag, ` map(`) {
				bad = append(bad, f+"（pagination 仍用 map 传参）: "+tag)
			}
		}
	}
	if len(bad) > 0 {
		t.Fatalf("存在未显式传构造结果的片段调用（%d 处）：\n%s", len(bad), strings.Join(bad, "\n"))
	}
	if badgeCalls < 190 {
		t.Fatalf("badge / taskBadge 短标签只剩 %d 处（实测下限 190）：是否有人删了徽标调用点，或改了片段写法", badgeCalls)
	}
	if pagCalls < 33 {
		t.Fatalf("pagination 显式调用只剩 %d 处（实测下限 33）：是否有人删了分页调用点，或改了片段路径", pagCalls)
	}
}

// TestComponentPropsSingleFragmentOwner 守「只有一套片段、属主不变」：
//   - 公共片段只在 pkg/view/ui/templates 有一份；
//   - 应用模板目录里没有同名副本被 include 命中（若有副本，复合 FS 会在装配期报冲突，
//     这里再静态核对一次，避免副本从未被 include 却潜伏在磁盘上）。
func TestComponentPropsSingleFragmentOwner(t *testing.T) {
	owner := map[string]string{
		"admin/partials/badge.html":             "../../pkg/view/ui/templates/admin/partials/badge.html",
		"admin/partials/task_status_badge.html": "../../pkg/view/ui/templates/admin/partials/task_status_badge.html",
		"admin/partials/ai_job_badge.html":      "../../pkg/view/ui/templates/admin/partials/ai_job_badge.html",
		"admin/partials/severity_badge.html":    "../../pkg/view/ui/templates/admin/partials/severity_badge.html",
		"admin/partials/pagination.html":        "../../pkg/view/ui/templates/admin/partials/pagination.html",
		"admin/partials/form_shell.html":        "../../pkg/view/ui/templates/admin/partials/form_shell.html",
		"admin/partials/form_field.html":        "../../pkg/view/ui/templates/admin/partials/form_field.html",
		"admin/partials/drawer_shell.html":      "../../pkg/view/ui/templates/admin/partials/drawer_shell.html",
		"admin/partials/empty_state.html":       "../../pkg/view/ui/templates/admin/partials/empty_state.html",
		"admin/partials/csrf_field.html":        "../../pkg/view/ui/templates/admin/partials/csrf_field.html",
		"admin/partials/created_link.html":      "../../pkg/view/ui/templates/admin/partials/created_link.html",
	}
	for logical, physical := range owner {
		if _, err := os.ReadFile(physical); err != nil {
			t.Fatalf("公共片段属主文件读不到 %s：%v", physical, err)
		}
		// 逻辑键经复合 FS 能读到（pkg 层），且应用磁盘目录里没有同名物理副本。
		if logical == "admin/partials/badge.html" && !strings.Contains(layeredTemplateSource(t, logical), "badge-") {
			t.Fatalf("%s 经复合 FS 读到的不是徽标片段", logical)
		}
		if (logical == "admin/partials/task_status_badge.html" ||
			logical == "admin/partials/ai_job_badge.html" ||
			logical == "admin/partials/severity_badge.html") &&
			!strings.Contains(layeredTemplateSource(t, logical), "{{badge(") {
			t.Fatalf("%s 经复合 FS 读到的不是徽标片段", logical)
		}
		if _, err := os.Stat(logical); err == nil {
			t.Fatalf("%s 在应用目录也有一份：片段的物理属主只能是 pkg/view/ui（逻辑键唯一属主由复合 FS 守）", logical)
		}
	}
}

func TestBadgeToneVocabulary(t *testing.T) {
	// 判据：badge 调用点的 tone 实参只能是词表内的档位（字面量或已知事实字段）。
	// 覆盖 pkg 片段本身，补 check-template-presentation.sh 不扫 pkg 的缺口。
	allowed := map[string]bool{"success": true, "warning": true, "danger": true, "mute": true, "info": true, "ok": true, "warn": true}
	literal := regexp.MustCompile(`badge\("([^"]*)"\s*,`)
	files := adminTemplateFiles(t)
	checked := 0
	for _, f := range files {
		src := stripJetComments(readFileString(t, f))
		for _, m := range literal.FindAllStringSubmatch(src, -1) {
			checked++
			if !allowed[m[1]] {
				t.Errorf("%s：badge 档位 %q 不在词表（success/warning/danger/mute/info/ok/warn）内 —— 自造档在 ui.css 没有别名，页面静默失色", f, m[1])
			}
		}
	}
	if checked == 0 {
		t.Fatal("没扫到任何字面量 badge 档位 —— 判据成了空转（写法变了？）")
	}

	// 片段自身也只用 .Tone 透传，不写死档位字面量。
	frag := layeredTemplateSource(t, "admin/partials/badge.html")
	if !strings.Contains(frag, `badge-{{.Tone}}`) {
		t.Fatalf("徽标片段必须从 .Tone 取档，实际 %s", frag)
	}
	if regexp.MustCompile(`badge-(success|warning|danger|mute|info|ok|warn)\b`).MatchString(stripJetComments(frag)) {
		t.Fatalf("徽标片段里写死了档位类名：档位应完全来自 .Tone")
	}
}

// TestInheritedTargetScopeIsEmptyOrReadOnly 是 T9「目标继承」的核对结论。
//
// 调研结论（2026-11-18）：**当前没有安全的只读子树可套 hx-target:inherited**。
// 抽屉开启按钮（data-drawer-open / 远程抽屉）的共同祖先里混有「无自身 target」的
// 写按钮，任何容器级的 hx-target 继承都会改写这些写按钮的落点。因此本轮以 0 处收口：
// 不制造用例凑计数，也不为降低计数放宽写 form 的 target/swap 判据。
//
// 判据形式：断言全仓（应用模板 + 公共模板）当前确实没有 hx-target=":inherited"
// / "inherited" 用法；将来若真有安全只读子树需要继承，这里会先红，要求同步更新
// 本用例的理由与写 form 门禁说明，而不是静默扩大范围。
func TestInheritedTargetScopeIsEmptyOrReadOnly(t *testing.T) {
	roots := []string{"admin", "partials", "workbench", "site", "fragments"}
	inherited := regexp.MustCompile(`hx-target\s*=\s*"[^"]*inherited`)
	writeTag := regexp.MustCompile(`\bhx-(post|put|patch|delete)\s*=`)
	found := 0
	for _, root := range roots {
		for _, f := range templateFilesUnder(t, root) {
			src := stripJetComments(layeredTemplateSource(t, f))
			if !inherited.MatchString(src) {
				continue
			}
			found++
			// 若将来出现继承，所在文件必须没有写请求标签 —— 只读子树才允许继承。
			if writeTag.MatchString(src) {
				t.Errorf("%s 同时含 hx-target:inherited 与写请求标签：容器继承会改写写按钮落点，写 form 必须自持 target/swap", f)
			}
		}
	}
	if found != 0 {
		t.Fatalf("本轮核对结论是 0 处只读目标继承，实际扫到 %d 处：请先确认真有安全的只读子树，并同步更新写 form 门禁说明", found)
	}
}

// TestPaginationBadgeMarkupHasNoHTMXOrWriteAttrs 守「片段只是展示」：
// 两个片段的标签上不出现任何 hx-* 或 data-write* 属性 —— 交互归调用页面声明，
// 片段不替页面决定请求目标、交换方式或写协议。
func TestPaginationBadgeMarkupHasNoHTMXOrWriteAttrs(t *testing.T) {
	for _, name := range []string{"admin/partials/pagination.html", "admin/partials/badge.html"} {
		src := stripJetComments(layeredTemplateSource(t, name))
		tag := regexp.MustCompile(`<[a-zA-Z][^>]*>`)
		for _, m := range tag.FindAllString(src, -1) {
			if strings.Contains(m, "hx-") || strings.Contains(m, "data-write") {
				t.Errorf("%s 的标签带交互属性：%s（片段只做展示）", name, m)
			}
		}
	}
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := readTemplateSource(path)
	if err != nil {
		t.Fatalf("读取模板 %s 失败: %v", path, err)
	}
	return b
}

// templateFilesUnder 返回复合 FS 任意层里以 root 为前缀的 .html 模板逻辑键。
func templateFilesUnder(t *testing.T, root string) []string {
	t.Helper()
	seen := map[string]bool{}
	var out []string
	for _, layer := range templateLayers(t) {
		err := fs.WalkDir(layer.fsys, root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) || err == fs.ErrNotExist {
					return nil
				}
				return err
			}
			if d.IsDir() || (!strings.HasSuffix(p, ".html") && !strings.HasSuffix(p, ".jet")) || seen[p] {
				return nil
			}
			seen[p] = true
			out = append(out, p)
			return nil
		})
		if err != nil {
			t.Fatalf("遍历模板根 %s 失败: %v", root, err)
		}
	}
	return out
}
