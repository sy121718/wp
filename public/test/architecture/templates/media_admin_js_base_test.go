package templates

import (
	"go_wp/public/test/architecture/internal/source"
	"os"
	"testing"
)

// 全部应用、画布和前台源文件由 TestPublicUIReuse 检查，此处保留媒体脚本的真实入口探针。
func TestJSGeneratedControlsCarryBaseClass(t *testing.T) {
	src, err := os.ReadFile("src/js/media-admin.ts")
	if err != nil {
		t.Fatal(err)
	}
	issues := scanControlScript(t, string(src))
	if len(issues) > 0 {
		t.Errorf("媒体库动态控件未复用公共部件: %v", issues)
	}
}

func scanControlScript(t *testing.T, src string) []string {
	t.Helper()
	code, err := source.TSCode(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !uiDOM.MatchString(code) {
		t.Fatal("未识别动态控件")
	}
	return uiReuseScan(code, true)
}

func TestJSControlScannerBadSamples(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{"裸写 text input（本轮漏网的原形）", "var a = document.createElement('input'); a.type = 'text';", false},
		{"裸写 textarea", "var a = document.createElement('textarea'); a.rows = 3;", false},
		{"裸写 select", "var a = document.createElement('select');", false},
		{"input 带 form-input", "var a = document.createElement('input'); a.className = 'form-input';", true},
		{"textarea 带 form-textarea", "var a = document.createElement('textarea'); a.className = 'form-textarea';", true},
		{"select 带 form-select", "var a = document.createElement('select'); a.className = 'form-select';", true},
		{"错配：input 挂 form-select 不算过", "var a = document.createElement('input'); a.className = 'form-select';", false},
		{"checkbox 也需公共标签", "var a = document.createElement('input'); a.type = 'checkbox';", false},
		{"radio 也需公共标签", "var a = document.createElement('input'); a.type = 'radio';", false},
		{"hidden 不吃基座", "var a = document.createElement('input'); a.type = 'hidden';", true},
		{"内联豁免缺理由 = 失败", "var a = document.createElement('input'); // js-base-skip:", false},
		{"注释附理由仍失败", "var a = document.createElement('input'); // js-base-skip: 前台控件族，外观在主题 CSS", false},
		{"注释里的基座类无效", "var a = document.createElement('input'); /* a.className = 'form-input'; */", false},
		{"其他目录不能套用富文本类", "var a = document.createElement('input');\na.className = 'sre-dialog-input';", false},
	}

	for _, c := range cases {
		issues := scanControlScript(t, c.src)
		if (len(issues) == 0) != c.want {
			t.Errorf("%s: 预期通过=%v，实际 %v", c.name, c.want, issues)
		}
	}
}

func TestRichEditorInputClassOwnership(t *testing.T) {
	for _, tc := range []struct {
		assignment string
		want       bool
	}{
		{"title.className = 'form-input sre-dialog-input';", true},
		{"title.className = 'sre-dialog-input';", false},
		{"other.className = 'form-input sre-dialog-input';", false},
		{"// title.className = 'form-input sre-dialog-input';", false},
		{"/* title.className = 'form-input sre-dialog-input'; */", false},
	} {
		issues := scanControlScript(t, "var title=document.createElement('input');\n"+tc.assignment)
		if (len(issues) == 0) != tc.want {
			t.Errorf("错误判定 %s: %v", tc.assignment, issues)
		}
	}
}
