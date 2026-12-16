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

// slideCase 驱动脚本里一条断言的结果。
type slideCase struct {
	Name   string `json:"name"`
	Ok     bool   `json:"ok"`
	Reason string `json:"reason"`
}

// TestSlideListRowRules 用真实执行验证轮播屏列表的行规则。
//
// 为什么不在 Go 侧重写一遍等价逻辑：面板里跑的是 slide-list.ts，两边分叉时
// 测试全绿、用户点开还是错的（同 canvas_field_test.go 的理由）。
// 这里把 slide-list.ts 用 esbuild 转成 CommonJS 后交给 node 真跑。
func TestSlideListRowRules(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("没有 node：跳过屏列表行的行为验证")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位用例文件路径")
	}
	srcPath := filepath.Join(filepath.Dir(file), "src", "js", "editor", "slide-list.ts")
	src, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("读取 slide-list.ts 失败: %v", err)
	}
	out := api.Transform(string(src), api.TransformOptions{
		Loader: api.LoaderTS,
		Format: api.FormatCommonJS,
		Target: api.ES2017,
	})
	if len(out.Errors) > 0 {
		t.Fatalf("slide-list.ts 转译失败: %+v", out.Errors)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "slide-list.cjs"), out.Code, 0o600); err != nil {
		t.Fatalf("写转译产物失败: %v", err)
	}
	// 源文件通过 i18n.js 取词；临时目录只验证屏列表行规则，给出回落原文的桩。
	if err := os.WriteFile(filepath.Join(dir, "i18n.js"), []byte("exports.wbText = function (_k, fallback) { return fallback; };\nexports.wbFormat = function (tpl, args) { return String(tpl).replace(/\\{(\\w+)\\}/g, function (m, k) { return Object.prototype.hasOwnProperty.call(args, k) ? String(args[k]) : m; }); };\n"), 0o600); err != nil {
		t.Fatalf("写 i18n 桩失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "driver.cjs"), []byte(slideDriverScript), 0o600); err != nil {
		t.Fatalf("写驱动脚本失败: %v", err)
	}
	raw, err := exec.Command(node, filepath.Join(dir, "driver.cjs")).Output()
	if err != nil {
		stderr := ""
		if ee, isExit := err.(*exec.ExitError); isExit {
			stderr = string(ee.Stderr)
		}
		t.Fatalf("node 执行屏列表规则失败: %v\n%s", err, stderr)
	}
	var cases []slideCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("解析驱动输出失败: %v\n%s", err, raw)
	}
	if len(cases) < 13 {
		t.Fatalf("驱动应覆盖 13 条规则，实际 %d 条: %s", len(cases), raw)
	}
	for _, c := range cases {
		if !c.Ok {
			t.Errorf("%s: %s", c.Name, c.Reason)
		}
	}
}

// slideDriverScript 在 node 里加载转译产物并断言屏列表行规则。
const slideDriverScript = `const m = require('./slide-list.cjs');
const rows = [];
function check(name, fail) { rows.push({ name: name, ok: !fail, reason: fail || '' }); }
function eq(name, got, want) {
    const a = JSON.stringify(got), b = JSON.stringify(want);
    check(name, a === b ? '' : 'got ' + a + ' want ' + b);
}

const leafHeading = { id: 'h1', type: 'core.heading', props: {}, children: [] };
const named = { id: 'c1', type: 'core.container', props: {}, children: [{ id: 'x1', type: 'core.text', name: '副标题', props: {}, children: [] }] };
const blank = { id: 'c2', type: 'core.container', props: {}, children: [] };
const nested = { id: 'c3', type: 'core.container', props: {}, children: [named] };

const labelOf = (t) => ({ 'core.heading': '标题', 'core.text': '文本', 'core.container': '容器' })[t] || '';
const twoInOne = { id: 'c4', type: 'core.container', props: {}, children: [leafHeading, named] };

eq('容器有子 → 首个子节点', m.slideContentOf(named), named.children[0]);
eq('空容器 → 空屏', m.slideContentOf(blank), null);
eq('原子组件自己就是内容', m.slideContentOf(leafHeading), leafHeading);
eq('缺失 → null', m.slideContentOf(null), null);

eq('无屏 → 无行', m.slideRowsOf([], labelOf), []);
eq('三屏行数据（含组件计数）', m.slideRowsOf([named, leafHeading, blank], labelOf), [
    { index: 1, label: '副标题', targetId: 'x1', empty: false, count: 1 },
    { index: 2, label: '标题', targetId: 'h1', empty: false, count: 1 },
    { index: 3, label: '空屏', targetId: 'c2', empty: true, count: 0 },
]);
eq('屏本身是容器时返回该容器（行标题再往里取一层）', m.slideContentOf(nested).id, 'c1');
eq('labelOf 缺条目时回落类型名', m.slideRowsOf([{ id: 'z', type: 'core.unknown', props: {}, children: [] }], labelOf)[0].label, 'core.unknown');
eq('复制的插入位置 = 原屏之后', [0, 1, 5].map(m.duplicateInsertIndex), [1, 2, 6]);

eq('组件计数：容器数子节点，原子算 1，空容器与缺失是 0',
    [m.slideCountOf(named), m.slideCountOf(twoInOne), m.slideCountOf(leafHeading), m.slideCountOf(blank), m.slideCountOf(null)],
    [1, 2, 1, 0, 0]);
eq('行内 +N 只在多组件时出现（count-1 > 0）',
    m.slideRowsOf([twoInOne, named, blank], labelOf).map((r) => (r.count > 1 ? r.count - 1 : 0)),
    [1, 0, 0]);
eq('屏包含判定：屏自身、子孙、屏外 id',
    [m.slideContains(named, 'c1'), m.slideContains(named, 'x1'), m.slideContains(named, 'zz'), m.slideContains(nested, 'x1'), m.slideContains(null, 'x1')],
    [true, true, false, true, false]);
eq('选中节点所在屏序号（0 = 不在任何屏里）',
    [m.slideRowIndexOf([named, twoInOne], 'x1'), m.slideRowIndexOf([named, twoInOne], 'h1'), m.slideRowIndexOf([named, twoInOne], 'nope'), m.slideRowIndexOf([], 'x1'), m.slideRowIndexOf([named], '')],
    [1, 2, 0, 0, 0]);

process.stdout.write(JSON.stringify(rows));`
