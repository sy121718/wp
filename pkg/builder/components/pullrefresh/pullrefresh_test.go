package pullrefresh

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{}`), &b)
	if !strings.Contains(b.String(), ".sky-c-x") {
		t.Error("CSS 应输出实例作用域根规则")
	}
}

func TestBuildViewLabel(t *testing.T) {
	if v := BuildView(parseProps(t, `{}`)); v.Label == "" {
		t.Error("应有可访问名称")
	}
}

func TestValidateEmpty(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空条目应报未完成")
	}
}

func TestEnhanceRegistered(t *testing.T) {
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, f := range b.Feats {
			if f == "data-pull-refresh" {
				return
			}
		}
	}
	t.Error("缺少 data-pull-refresh 增强特征")
}
