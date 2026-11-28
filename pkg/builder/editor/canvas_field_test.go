package editor_test

import (
	json "go_wp/pkg/jsonx"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
)

// fieldCaseResult 是驱动脚本里一条断言的结果。
type fieldCaseResult struct {
	Name   string          `json:"name"`
	Ok     bool            `json:"ok"`
	Reason string          `json:"reason"`
	Props  json.RawMessage `json:"props"`
}

// TestCanvasFieldWriteRules 用真实执行验证画布字段回写的判据。
//
// 为什么不在 Go 侧重写一遍等价逻辑：那样测的是「Go 版本」，而画布跑的是 TS 版本，
// 两边分叉时测试全绿、用户点进去仍然改错。这里把 canvas-field.ts 用 esbuild 转成
// CommonJS 后用 node 真跑一遍，断言的是画布真正会执行的那份代码。
func TestCanvasFieldWriteRules(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("没有 node：跳过画布字段回写的行为验证")
	}

	// 源文件路径按用例文件定位，不依赖工作目录（同包其它用例会 t.Chdir）。
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位用例文件路径")
	}
	srcPath := filepath.Join(filepath.Dir(file), "src", "js", "editor", "canvas-field.ts")
	src, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("读取 canvas-field.ts 失败: %v", err)
	}

	out := api.Transform(string(src), api.TransformOptions{
		Loader: api.LoaderTS,
		Format: api.FormatCommonJS,
		Target: api.ES2017,
	})
	if len(out.Errors) > 0 {
		t.Fatalf("canvas-field.ts 转译失败: %+v", out.Errors)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "canvas-field.cjs"), out.Code, 0o600); err != nil {
		t.Fatalf("写转译产物失败: %v", err)
	}
	driver := filepath.Join(dir, "driver.cjs")
	if err := os.WriteFile(driver, []byte(fieldDriverScript), 0o600); err != nil {
		t.Fatalf("写驱动脚本失败: %v", err)
	}

	raw, err := exec.Command(node, driver).Output()
	if err != nil {
		stderr := ""
		if ee, isExit := err.(*exec.ExitError); isExit {
			stderr = string(ee.Stderr)
		}
		t.Fatalf("node 执行画布字段回写失败: %v\n%s", err, stderr)
	}
	var results []fieldCaseResult
	if err := json.Unmarshal(raw, &results); err != nil {
		t.Fatalf("解析驱动输出失败: %v\n%s", err, raw)
	}
	if len(results) < 10 {
		t.Fatalf("驱动只跑了 %d 条断言，不像是完整用例集", len(results))
	}

	byName := map[string]fieldCaseResult{}
	for _, r := range results {
		byName[r.Name] = r
	}
	for name, want := range map[string]struct {
		ok     bool
		reason string
		props  string
	}{
		"caption":             {true, "", `{"caption":"新 标题"}`},
		"caption-empty":       {false, "empty-caption", `{"caption":"旧标题"}`},
		"header":              {true, "", `{"headers":["A","新的列"]}`},
		"header-empty":        {false, "empty-header", `{"headers":["A","B"]}`},
		"header-out-of-range": {false, "out-of-range", `{"headers":["A","B"]}`},
		"cell":                {true, "", `{"rows":[["X","改过的"],["Z","W"]]}`},
		"cell-empty":          {true, "", `{"rows":[["X",""]]}`},
		"cell-out-of-range":   {false, "out-of-range", `{"rows":[["X","Y"]]}`},
		"cell-row-out-range":  {false, "out-of-range", `{"rows":[["X","Y"]]}`},
		"unknown-field":       {false, "unknown-field", `{}`},
		"normalize":           {true, "", `{"caption":"第一行 第二行"}`},
		"truncate":            {true, "", ""},
	} {
		got, ok := byName[name]
		if !ok {
			t.Errorf("缺断言 %q（驱动没跑这条）", name)
			continue
		}
		if got.Ok != want.ok || got.Reason != want.reason {
			t.Errorf("%s: ok=%v reason=%q，预期 ok=%v reason=%q", name, got.Ok, got.Reason, want.ok, want.reason)
		}
		if want.props != "" && string(got.Props) != want.props {
			t.Errorf("%s: props=%s，预期 %s", name, got.Props, want.props)
		}
		if name == "truncate" {
			var props struct {
				Caption string `json:"caption"`
			}
			if err := json.Unmarshal(got.Props, &props); err != nil {
				t.Errorf("truncate: 解析 props 失败: %v", err)
			} else if len(props.Caption) != 100 {
				t.Errorf("truncate: 标题长度 %d，预期截到 100（组件控件的 maxlen）", len(props.Caption))
			}
		}
	}
}

// fieldDriverScript 在 node 里加载转译后的模块，逐条跑断言并输出 JSON。
const fieldDriverScript = `
const { applyCanvasField } = require('./canvas-field.cjs');
const cases = [];
function run(name, node, field, value) {
  const res = applyCanvasField(node, field, value);
  cases.push({ name, ok: res.ok, reason: res.reason || '', props: node.props });
}
run('caption', { props: { caption: '旧标题' } }, 'caption', '  新\n标题  ');
run('caption-empty', { props: { caption: '旧标题' } }, 'caption', '   ');
run('header', { props: { headers: ['A', 'B'] } }, 'header:1', '新的列');
run('header-empty', { props: { headers: ['A', 'B'] } }, 'header:0', '');
run('header-out-of-range', { props: { headers: ['A', 'B'] } }, 'header:5', 'X');
run('cell', { props: { rows: [['X', 'Y'], ['Z', 'W']] } }, 'cell:0:1', '改过的');
run('cell-empty', { props: { rows: [['X', 'Y']] } }, 'cell:0:1', '');
run('cell-out-of-range', { props: { rows: [['X', 'Y']] } }, 'cell:0:9', 'X');
run('cell-row-out-range', { props: { rows: [['X', 'Y']] } }, 'cell:7:0', 'X');
run('unknown-field', { props: {} }, 'body:0', 'X');
run('normalize', { props: { caption: 'x' } }, 'caption', '第一行\n\n第二行');
run('truncate', { props: { caption: 'x' } }, 'caption', 'a'.repeat(500));
process.stdout.write(JSON.stringify(cases));
`
