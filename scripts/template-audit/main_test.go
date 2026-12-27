package main

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sample = "internal/templates/admin/product/detail.html"

func TestCandidates(t *testing.T) {
	src := `{* {{extends "ignored"}}
{{csrf := 1}} *}
{{extends "../layout.html"}}
{{import "../partials/list_shell.html"}}
{{block pageTitle()}}标题{{end}}
{{block topbarTitle()}}标题{{end}}
{{block body()}}
{{csrf := .Token}}
{{x := ""}}{{if isset(.Name)}}{{x = .Name}}{{end}}
{{if isset(canAccess) && canAccess("url") && isset(.Buttons["k"])}}{{end}}
{{range _, row := .Rows}}{{end}}
`
	for i := 0; i < 18; i++ {
		src += fmt.Sprintf("{{v%d := .X}}\n", i)
	}
	f := analyze(sample, []byte(src+"<section x-list-card>{{csrf}}{{late := 1}}"+strings.Repeat("{{x}}", 8)))
	if f.Module != "product" || f.Category != "page" || f.Pre != 20 || f.Max != 10 || len(f.Names) != 18 {
		t.Fatalf("统计错误: %+v", f)
	}
	for k, n := range map[string]int{"title": 6, "csrf": 8, "probe": 10, "mixed": 10, "list": 4, "init": 9, "pre10": 19, "pre20": 29, "dense": 30, "single": 12} {
		if lines := f.Hits[k]; len(lines) == 0 || lines[0] != n {
			t.Errorf("%s 应命中第 %d 行，实际 %v", k, n, lines)
		}
	}
	var sum = totals{}
	sum.add(f)
	if sum["single"] != 1 || sum["names"] != 18 {
		t.Fatal(sum)
	}
}

func TestExclusions(t *testing.T) {
	if f := analyze(sample, []byte(`{* {{extends "fake"}} *}`)); f.Category != "admin-other" {
		t.Fatal(f)
	}
	for _, boundary := range []string{"<div>", `{{include "part"}}`, `{{yield card()}}`} {
		src := `{{extends "layout"}}
{{import "../partials/list_shell.html"}}
{{block pageTitle()}}A{{end}}{{block topbarTitle()}}B{{end}}
{{block body()}}{{csrf = .Token}}{{if canAccess("url")}}{{end}}
{* isset(.Buttons["a"]) isset(canAccess) *}
` + boundary + `{{late := 1}}<section x-list-card>{{yield listCardOpen()}}`
		if f := analyze(sample, []byte(src)); len(f.Hits) != 0 || f.Pre != 0 {
			t.Fatal(f)
		}
	}
}

func TestInventoryAndComparison(t *testing.T) {
	t.Chdir(t.TempDir())
	put := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := scan(); err == nil {
		t.Fatal("缺失扫描根目录应失败")
	}
	for _, r := range roots {
		put(r+"/demo.html", "中文")
		for _, skip := range []string{"testdata", "static", "vendor", "fixtures", "golden"} {
			put(r+"/"+skip+"/demo.html", "忽略")
		}
	}
	put(sample, `{{extends "layout"}}`)
	put("internal/templates/ignore.go", "ignore")
	a, err := scan()
	if err != nil || len(a.Files) != 5 {
		t.Fatal(err, a.Files)
	}
	data, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	put("before.json", string(data))
	b, err := readBaseline("before.json")
	if err != nil || len(changes(a, b)) != 0 {
		t.Fatal(err)
	}
	put("broken.json", strings.Replace(string(data), a.Digest, "bad", 1))
	if _, err := readBaseline("broken.json"); err == nil {
		t.Fatal("摘要不符应拒绝")
	}
	put("old.json", strings.Replace(string(data), version, "v0", 1))
	if _, err := readBaseline("old.json"); err == nil {
		t.Fatal("旧口径应拒绝")
	}
	delete(b.Files, sample)
	b.Files["added.html"] = fileInfo{}
	b.Files["internal/templates/demo.html"] = fileInfo{SHA256: "changed"}
	if got := changes(a, b); !slices.Equal(got, []string{"- " + sample, "~ internal/templates/demo.html map[] -> map[]", "+ added.html"}) {
		t.Fatal(got)
	}
}

func TestNativeListImportCandidates(t *testing.T) {
	const prefix = `{{extends "layout"}}
{{import "../partials/list_shell.html"}}
{{block body()}}`
	for _, tc := range []struct {
		body string
		hit  bool
	}{
		{`<section x-list-filter></section>`, true},
		{`<section
   x-list-card title="示例"></section>`, true},
		{`<section data-x-list-card></section>`, false},
		{`<section x-list-card-extra></section>`, false},
		{`{* <section x-list-card></section> *}`, false},
		{`<section x-list-card></section>{{yield listCardTools()}}`, false},
	} {
		f := analyze(sample, []byte(prefix+tc.body+"{{end}}"))
		if (len(f.Hits["list"]) > 0) != tc.hit {
			t.Errorf("%s 列表导入统计不符：%v", tc.body, f.Hits)
		}
	}
}
