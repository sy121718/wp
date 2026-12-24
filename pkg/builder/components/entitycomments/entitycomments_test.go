package entitycomments

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestBuildViewStaticAndCurrent(t *testing.T) {
	st, err := BuildView(&Props{DataMode: ModeStatic, Heading: "评论"}, nil)
	if err != nil {
		t.Fatalf("BuildView(static): %v", err)
	}
	if !st.Static || len(st.DemoItems) != 2 {
		t.Fatalf("静态模式评论流异常: %+v", st)
	}

	if _, err := BuildView(&Props{DataMode: ModeCurrent}, &core.RenderContext{}); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("缺少工程与实体应返回 ErrIncompleteNode，实际 %v", err)
	}

	cur, err := BuildView(&Props{
		DataMode:   ModeCurrent,
		EntityType: "article",
		EntityID:   "post-1",
		PageSize:   15,
	}, &core.RenderContext{ProjectID: "proj-1"})
	if err != nil {
		t.Fatalf("BuildView(current): %v", err)
	}
	if cur.Static || !strings.Contains(cur.ListURL, "entityId=post-1") || cur.SubmitURL != "/api/site/comments" {
		t.Fatalf("当前文章评论接口参数异常: %+v", cur)
	}
}

func TestCompileCSSScopedRating(t *testing.T) {
	var b core.CSSBuckets
	CompileCSS("reviews", nil, &b)
	css := strings.Join(strings.Fields(b.String()), " ")
	scope := "." + core.NodeClass("reviews") + " .sky-ec-"
	for _, rule := range []string{
		scope + "form[hidden], " + scope + "rating[hidden], " + scope + "rate-picker[hidden] { display: none;",
		scope + "star-btn { padding: 2px 4px;",
		"@media (max-width: 767px) { " + scope + "rating { grid-template-columns: 1fr;",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("评论组件编译后缺少规则 %q", rule)
		}
	}
}
