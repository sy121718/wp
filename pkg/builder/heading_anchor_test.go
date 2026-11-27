package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestHeadingAnchorRootAndPrimaryCopy(t *testing.T) {
	set := frontendComponentSet(t)
	for _, subtitle := range []string{"", "副标题"} {
		page := &Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}, Root: []*core.Node{
			withChildren("track", "core.marquee", `{}`, probeNode("title", "core.heading", `{"text":"标题","anchorId":"chapter","subtitle":"`+subtitle+`"}`)),
		}}
		cp, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(cp.HTML, `id="chapter"`) != 1 {
			t.Fatalf("作者锚点应仅主实例一次: %s", cp.HTML)
		}
		if strings.Count(cp.HTML, "sky-c-title") < 2 {
			t.Fatal("未覆盖重复副本")
		}
		if subtitle == "" && !strings.Contains(cp.HTML, `<h2 id="chapter" class="sky-c-title"`) {
			t.Fatal(cp.HTML)
		}
		if subtitle != "" && !strings.Contains(cp.HTML, `<div class="sky-c-title sky-heading-wrap" id="chapter"`) {
			t.Fatal(cp.HTML)
		}
	}
}

func TestHeadingAnchorEmptyAndDuplicate(t *testing.T) {
	set := frontendComponentSet(t)
	page := &Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}, Root: []*core.Node{probeNode("plain", "core.heading", `{"text":"普通标题"}`)}}
	cp, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cp.HTML, ` id=`) {
		t.Fatal("空锚点不应输出 ID")
	}
	page.Root = []*core.Node{probeNode("a", "core.heading", `{"text":"一","anchorId":"shared"}`), probeNode("b", "core.heading", `{"text":"二","anchorId":"shared"}`)}
	if _, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish)); err == nil {
		t.Fatal("重复标题锚点未拒绝")
	}
}

func TestHeadingAnchorConflictOrder(t *testing.T) {
	set := frontendComponentSet(t)
	for _, reverse := range []bool{false, true} {
		roots := []*core.Node{probeNode("one", "core.heading", `{"text":"一","anchorId":"two"}`), probeNode("two", "core.heading", `{"text":"二"}`)}
		if reverse {
			roots[0], roots[1] = roots[1], roots[0]
		}
		_, err := Compile(&Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}, Root: roots}, WithComponentSet(set), WithCompileMode(CompileModePublish))
		if err == nil {
			t.Fatalf("节点和作者锚点冲突未拒绝 reverse=%v", reverse)
		}
	}
}
