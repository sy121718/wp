package templates

import (
	"bytes"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
	"golang.org/x/net/html"
)

type accessCase struct {
	// 控制器已按路由守卫确定的权限事实，随本次请求一起切换。
	permissionField string
	data            map[string]any
	caller          string
	check           func(*testing.T, string, bool)
}

func accessGroup(name string) string {
	if _, err := fs.Stat(ui.TemplatesFS(), name); err == nil {
		return "ui"
	}
	switch strings.Split(name, "/")[1] {
	case "order", "inventory", "purchase", "payment", "cart", "subscription", "giftcard", "affiliate":
		return "sales"
	case "product", "content", "contenttemplate", "block", "media", "page", "l10n", "navigation", "comment":
		return "catalog"
	}
	return "admin"
}

// 直接执行每个页面或片段。只声明块的文件由真实调用语法提供入参，不把编译成功当成渲染成功。
func TestAdminAccessMatrix(t *testing.T) {
	resolver, strict := jet.RoutePort()
	jet.SetRoutePort(resolver, true)
	t.Cleanup(func() { jet.SetRoutePort(resolver, strict) })
	views := map[string]ReleaseFieldViewForTest{}
	for _, v := range releaseViews {
		views[strings.TrimSuffix(v.Name, ".html")+".html"] = v
	}
	set := groupDSet(t)
	paths := map[string][]string{}
	for _, key := range embeddedTemplateKeys(t) {
		name := strings.TrimPrefix(key, "/")
		if strings.HasPrefix(name, "admin/") {
			group := accessGroup(name)
			paths[group] = append(paths[group], name)
		}
	}
	for _, suite := range []struct {
		group string
		cases map[string]accessCase
	}{
		{"ui", adminUIAccessCases()},
		{"sales", adminSalesAccessCases()},
		{"catalog", adminCatalogAccessCases()},
		{"admin", adminOtherAccessCases()},
	} {
		t.Run(suite.group, func(t *testing.T) {
			if len(paths[suite.group]) == 0 {
				t.Fatal("模板源未包含该组文件")
			}
			for _, name := range paths[suite.group] {
				t.Run(name, func(t *testing.T) {
					sample := suite.cases[name]
					tmpl, err := set.GetTemplate(name)
					if err != nil {
						t.Fatal(err)
					}
					if sample.caller != "" {
						if !strings.Contains(sample.caller, name) {
							t.Fatal("调用夹具没有引用目标模板")
						}
						tmpl, err = set.Parse("admin/access_probe.html", sample.caller)
						if err != nil {
							t.Fatal(err)
						}
					}
					for _, allow := range []bool{true, false} {
						data := adminShellData()
						if v, ok := views[name]; ok {
							maps.Copy(data, view.ViewMap(v.Data))
							view.AttachPagination(data, v.Data)
							maps.Copy(data, v.Optional)
						}
						maps.Copy(data, sample.data)
						if sample.permissionField != "" {
							data[sample.permissionField] = allow
						}
						vars := groupDRenderScope().VarMap()
						vars.Set("canAccess", func(string, ...string) bool { return allow })
						vars.Set("resource", func(path, method string) *view.Resource {
							if allow {
								return &view.Resource{URL: path, Title: path}
							}
							return nil
						})
						var buf bytes.Buffer
						if err := tmpl.Execute(&buf, vars, data); err != nil {
							t.Errorf("授权 %v %v", allow, err)
							continue
						}
						out := strings.TrimSpace(buf.String())
						if allow && out == "" {
							t.Error("允许时无输出")
						}
						checkAccessMarkup(t, out, allow)
						// 仅导出完整文档，原生桌面验收使用同一份权限样本。
						if dir := os.Getenv("GOWP_DESKTOP_FIXTURES"); dir != "" && strings.HasPrefix(strings.ToLower(out), "<!doctype html") {
							path := filepath.Join(dir, name, map[bool]string{true: "allow.html", false: "deny.html"}[allow])
							if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
								t.Fatal(err)
							}
							if err := os.WriteFile(path, []byte(out), 0600); err != nil {
								t.Fatal(err)
							}
						}
						if sample.check != nil {
							sample.check(t, out, allow)
						}
					}
				})
			}
		})
	}
}

// 片段可能从表格行开始，使用分词器以免整页解析丢弃孤立的行或单元格。
// 只读表单可以保留字段，拒绝授权后不得留下可用的提交入口，含 form 指向表外的按钮。
func checkAccessMarkup(t *testing.T, body string, allow bool) {
	t.Helper()
	z := html.NewTokenizer(strings.NewReader(body))
	ids := map[string]bool{}
	postForms := map[string]string{}
	var form string
	var buttons []string
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				t.Fatal(z.Err())
			}
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken && kind != html.EndTagToken {
			continue
		}
		tag := z.Token()
		if kind == html.EndTagToken {
			if tag.Data == "form" {
				form = ""
			}
			continue
		}
		var id, method, action, typ, owner string
		disabled := false
		for _, a := range tag.Attr {
			switch a.Key {
			case "id":
				id = a.Val
			case "method":
				method = a.Val
			case "action":
				action = a.Val
			case "type":
				typ = a.Val
			case "form":
				owner = a.Val
			case "disabled":
				disabled = true
			}
		}
		if id != "" {
			if ids[id] {
				t.Errorf("授权 %v 时重复 id %q", allow, id)
			}
			ids[id] = true
		}
		if allow {
			continue
		}
		if tag.Data == "form" {
			form = id
			if form == "" {
				form = "#" + action
			}
			if strings.EqualFold(method, "post") && (strings.HasPrefix(action, "/admin/") || strings.HasPrefix(action, "/api/")) {
				postForms[form] = action
			}
		}
		if !disabled && (tag.Data == "button" && typ == "" || (tag.Data == "button" || tag.Data == "input") && strings.EqualFold(typ, "submit")) {
			if owner == "" {
				owner = form
			}
			buttons = append(buttons, owner)
		}
	}
	for _, owner := range buttons {
		if action, ok := postForms[owner]; ok {
			t.Errorf("拒绝授权后仍可提交 %s", action)
		}
	}
}
