package templates

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/jsonx"
)

// Jet 提示由注册表和内建语法生成，check-jetcheck 同时校验生成物是否最新。
// 双向比对确保每个新增名字都有职责说明，已删除的指令也不能继续出现在现行清单。
func TestJetDirectiveInventory(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile("../../docs/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	type attribute struct{ Name string }
	var data struct {
		Global []attribute `json:"globalAttributes"`
		Tags   []struct{ Attributes []attribute }
	}
	if err := jsonx.Unmarshal(read("html-custom-data.json"), &data); err != nil {
		t.Fatal(err)
	}
	active := map[string]bool{}
	collect := func(attrs []attribute) {
		for _, a := range attrs {
			if strings.HasPrefix(a.Name, "x-") {
				active[a.Name] = true
			}
		}
	}
	collect(data.Global)
	for _, tag := range data.Tags {
		collect(tag.Attributes)
	}
	for _, name := range []string{"x-badge", "x-empty", "x-data-list", "x-bulk-btn"} {
		if active[name] {
			t.Errorf("%s 已由原生 HTML 替代，禁止重新注册", name)
		}
	}
	if len(active) == 0 {
		t.Fatal("未读到 Jet 指令")
	}
	rows := regexp.MustCompile("(?m)^\\| `(x-[a-z-]+)` \\| [^|\\n]+ \\|$").FindAllSubmatch(read("jet-directives.md"), -1)
	for _, row := range rows {
		name := string(row[1])
		if !active[name] {
			t.Errorf("%s 未注册或重复记录", name)
		}
		delete(active, name)
	}
	for name := range active {
		t.Errorf("%s 缺少职责说明，请先核对原生 HTML 和 CSS 能否替代", name)
	}
}
