package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	viewjet "go_wp/pkg/view/jet"
)

func TestWriteFormsHaveSingleSubmitProtocol(t *testing.T) {
	root := repoRoot(t)
	tplRoot := filepath.Join(root, "internal", "templates")

	formTag := regexp.MustCompile(`(?is)<form\b(?:[^>"']|"[^"]*"|'[^']*')*>`)
	hxVerb := regexp.MustCompile(`\bhx-(?:post|put|patch|delete|get)\s*=`)
	native := regexp.MustCompile(`\bdata-write-(?:api|target|swap)\s*=`)

	hits := map[string]int{}
	err := filepath.Walk(tplRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(root, path)
		for _, tag := range formTag.FindAllString(string(b), -1) {
			if hxVerb.MatchString(tag) && native.MatchString(tag) {
				hits[filepath.ToSlash(rel)]++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历模板失败: %v", err)
	}

	for file, n := range hits {
		t.Logf("%s 有 %d 个表单同时挂了 hx-* 与原生写表单声明 —— 一次点击会被两个基座各接管一次", file, n)
	}
	assertBudget(t, hits, nil, "同一个写表单只能挂一套提交声明（HTMX 或原生 POST）")
}

// TestWriteBaseEntryGuardsOnUrl 锁住「写基座只认领声明过的写表单」：
// data-write-url 旧协议已退役，现行契约是 data-write 认领标记 + 原生 POST；
// 基座不得接管普通筛选 / 搜索表单，也不得自带 URL 执行器。
func TestWriteBaseEntryGuardsOnUrl(t *testing.T) {
	src := readFile(t, filepath.Join(repoRoot(t),
		"pkg/view/ui/assets/js/ui/request.js"))
	if strings.Contains(src, "data-write-url") {
		t.Fatal("request.js 仍引用已退役的 data-write-url —— 旧执行器不应复活")
	}
	if !strings.Contains(src, "data-write'") && !strings.Contains(src, "data-write\"") {
		t.Fatal("request.js 不再按 data-write 认领标记判断写表单 —— 会误接管普通筛选/搜索表单")
	}
	if !strings.Contains(src, `document.addEventListener("submit"`) && !strings.Contains(src, "document.addEventListener('submit'") {
		t.Fatal("request.js 缺少 submit 拦截入口：预览态与未认领表单将发出真实请求")
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return string(b)
}

func TestNativeWriteActionDeclarations(t *testing.T) {
	for _, tc := range []struct {
		tag   string
		count int
	}{
		{`<form :action='edit ? "/update" : "/create"'>`, 1},
		{`<form action="/save" :action="endpoint">`, 2},
		{`<form :action="first" :action="second">`, 2},
		{`<form data-action="other" formaction="/other">`, 0},
	} {
		if n := len(nativeActionRe.FindAllStringSubmatch(tc.tag, -1)); n != tc.count {
			t.Errorf("%s 的 action 数量为 %d，应为 %d", tc.tag, n, tc.count)
		}
	}
}

// 复刻预演消费结构化 JSON，必须由专属脚本接管。共享写基座只处理 HTML 和操作回执。
func TestReplicaFormUsesJSONConsumer(t *testing.T) {
	root := repoRoot(t)
	router := readFile(t, filepath.Join(root, "internal/module/ai/http/ai_router.go"))
	if !regexp.MustCompile(`POST\("/ai/workbench/replica",[^\n]*wh\.Replica\)\.JSON\(\)`).MatchString(router) {
		t.Error("复刻预演必须返回 JSON")
	}
	dir := filepath.Join(root, "internal/templates/src/js/home-workbench")
	if !strings.Contains(readFile(t, filepath.Join(dir, "index.ts")), "bindReplica(host,") {
		t.Error("工作台未装配复刻预演")
	}
	consumer := readFile(t, filepath.Join(dir, "replica.ts"))
	for _, part := range []string{"form.addEventListener('submit'", "event.preventDefault()", "new FormData(form)", "fetch(form.action", "X-CSRF-Token", "isReplica(result,"} {
		if !strings.Contains(consumer, part) {
			t.Errorf("复刻预演缺少专属提交处理 %q", part)
		}
	}
}

// 检查实际写表单。只承载勾选项的无 action 表单、访客整页 POST 和 Jet 短标签不直接挂原生请求脚本。
func TestAdminFormsDeclareWriteProtocol(t *testing.T) {
	replicaForms, previewForms := 0, 0
	root := repoRoot(t)
	formTag := regexp.MustCompile(`(?is)<form\b(?:[^>"']|"[^"]*"|'[^']*')*>`)
	mark := regexp.MustCompile(`(?:\s|\}\})data-write(?:\s|=|>|\{\{)`)
	post := regexp.MustCompile(`(?i)\smethod\s*=\s*(?:"post"|'post')`)
	target := regexp.MustCompile(`\sdata-write-target\s*=\s*["'][^"']+["']`)
	swap := regexp.MustCompile(`\sdata-write-swap\s*=\s*["'][^"']+["']`)
	shell := regexp.MustCompile(`\sx-(?:action|write|drawer)\b`)
	for _, dir := range []string{"internal/templates/admin", "internal/templates/workbench", "internal/templates/fragments", "pkg/view/ui/templates", "pkg/builder/editor/templates"} {
		err := filepath.Walk(filepath.Join(root, dir), func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".html") {
				return err
			}
			raw := jetCommentRe.ReplaceAllString(readFile(t, path), "")
			for _, tag := range formTag.FindAllString(raw, -1) {
				if shell.MatchString(tag) {
					continue
				}
				actions := nativeActionRe.FindAllStringSubmatch(tag, -1)
				if strings.Contains(tag, ` id="wb-preview-form"`) {
					previewForms++
					if dir != "internal/templates/workbench" || !post.MatchString(tag) || len(actions) != 1 || !strings.Contains(tag, `:action="previewPath"`) || strings.Contains(tag, "data-write") {
						t.Errorf("%s 画布预览只能提交到模板声明的预览地址并返回独立文档", path)
					}
					continue
				}
				if strings.Contains(tag, ` id="wb-replica-form"`) {
					replicaForms++
					if !post.MatchString(tag) || len(actions) != 1 || actions[0][1]+actions[0][2] != "/admin/ai/workbench/replica" ||
						!strings.Contains(tag, `enctype="multipart/form-data"`) || strings.Contains(tag, "data-write") {
						t.Errorf("%s 复刻预演必须独立提交 multipart POST 并由专属脚本消费 JSON，不能混挂共享写协议", path)
					}
					continue
				}
				siteFragment := dir == "internal/templates/fragments" && strings.HasPrefix(info.Name(), "site_")
				adminPost := !siteFragment && post.MatchString(tag) && len(actions) > 0
				if !adminPost && !mark.MatchString(tag) && !target.MatchString(tag) && !swap.MatchString(tag) {
					continue
				}
				if !mark.MatchString(tag) || !post.MatchString(tag) || len(actions) != 1 || actions[0][1]+actions[0][2] == "" ||
					target.MatchString(tag) != swap.MatchString(tag) {
					t.Errorf("%s 原生写表单必须声明 data-write、POST、唯一 action，非默认目标须成对声明 data-write-target 和 data-write-swap：%s", path, tag)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("遍历模板失败: %v", err)
		}
	}
	if previewForms != 1 {
		t.Errorf("画布应共用一份预览表单，实际 %d", previewForms)
	}
	if replicaForms != 1 {
		t.Errorf("工作台应有一个复刻预演表单，实际 %d", replicaForms)
	}
}

// 后台和工作台只生成原生交互声明。访客保留独立的脚本入口。
func TestAdminTemplatesUseNativeInteractions(t *testing.T) {
	hxAttr := regexp.MustCompile(`(?i)(?:^|\s|\}\}):?(?:hx-[a-z][a-z0-9:-]*|data-hx-(?:get|post|patch|put|delete|target|swap|swap-oob|trigger|include|headers|boost|vals|sync|disable))(?:\s|=|/?>|\{\{)`)
	root := repoRoot(t)
	submitter := regexp.MustCompile(`(?is)<(?:button|input)\b[^>]*\sformaction\s*=[^>]*>`)
	for _, dir := range []string{"internal/templates/admin", "internal/templates/workbench", "internal/templates/fragments", "pkg/builder/editor/templates", "pkg/view/ui/templates/admin"} {
		err := filepath.Walk(filepath.Join(root, dir), func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".html") {
				return err
			}
			if dir == "internal/templates/fragments" && strings.HasPrefix(info.Name(), "site_") {
				return nil
			}
			src := jetCommentRe.ReplaceAllString(readFile(t, path), "")
			rel, _ := filepath.Rel(root, path)
			expanded, err := viewjet.ExpandAdminSugar(filepath.ToSlash(rel), src)
			if err != nil {
				return err
			}
			// 同时检查作者输入与 Jet 生成的实际标签，防止公共指令重新引入请求属性。
			for _, source := range []string{src, expanded} {
				if attr := hxAttr.FindString(source); attr != "" {
					t.Errorf("%s 出现 HTMX 属性 %q，请用表单、链接及 data-read-* / data-write-* 声明交互", rel, strings.TrimSpace(attr))
					break
				}
			}
			for _, tag := range submitter.FindAllString(expanded, -1) {
				if !strings.Contains(tag, `type="submit"`) || !strings.Contains(tag, "data-write-target=") || !strings.Contains(tag, "data-write-swap=") {
					t.Errorf("%s 独立提交按钮缺少提交类型或目标与替换方式：%s", rel, tag)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
