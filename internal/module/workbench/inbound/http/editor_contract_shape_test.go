package workbenchhttp

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	workbenchdto "go_wp/internal/module/workbench/dto"
	json "go_wp/pkg/jsonx"
)

// 编辑器契约的 TS 镜像与 Go 真源对账。
//
// 为什么需要：pkg/builder/editor/src/js/editor/contracts.ts 是 Go 结构体的手写
// 镜像 —— 字段名、可缺省性都是两边各写一次。改 Go 的 json tag 而忘了改 TS，
// 编译期不会报错（TS 只知道镜像说的那样），运行时表现为「字段永远是 undefined」。
// 这类故障不会 500、不会打日志，只是某个面板悄悄不工作。
//
// 判据是**键集合相等**：TS interface 里声明的字段名，必须与真实 Go 值经 jsonx
// 编码后的键集合一致。不比较类型 —— 类型由 tsc 在消费点收窄，那才是严格的；
// 这里只守住「有没有这个字段」这条更早失效的契约。
//
// 只覆盖真正被 TS 读取的那几个结构。整包镜像一遍会把大量编辑器不消费的字段
// 也拖进来，反而让这条门禁的意图变模糊。

// contractsRel 是 TS 镜像文件；相对仓库根。
const contractsRel = "pkg/builder/editor/src/js/editor/contracts.ts"

// tsInterfaceFieldRe 从 interface 块内抓字段名。
//
// 形如 `    id: string;` 或 `    actions?: Record<string, ActionTarget>;`，
// 方法签名（带 `(`）与注释行不算。
var tsInterfaceFieldRe = regexp.MustCompile(`(?m)^\s{4}([A-Za-z_$][\w$]*)\??\s*:`)

func TestEditorContractsMirrorGoShapes(t *testing.T) {
	root := repoRootFromTest(t)
	src, err := os.ReadFile(filepath.Join(root, contractsRel))
	if err != nil {
		t.Fatalf("读取 %s: %v", contractsRel, err)
	}
	ts := string(src)

	cases := []struct {
		tsInterface string
		goSample    any
		// 说明：Go 侧实际编码出来的键可能与结构体字段数不同（omitempty 不影响
		// 键的存在性判断，因为我们给样本填满值）。
		note string
	}{
		{
			tsInterface: "ComponentNode",
			goSample: core.Node{
				ID: "n1", Type: "core.text",
				Props:    mustRaw(`{}`),
				Children: []*core.Node{},
				Name:     "x", Hidden: false, Locked: false,
				Actions: map[string]core.ActionTarget{"click": {Kind: core.ActionPage, PageID: "p1"}},
			},
			note: "节点树的每个节点都按它读",
		},
		{
			tsInterface: "Control",
			goSample:    fullControl(),
			note:        "检查器按它渲染控件",
		},
		{
			tsInterface: "EditTarget",
			goSample: workbenchdto.EditTarget{
				Type: "page",
				Save: workbenchdto.TargetEndpoint{Path: "/api/page/draft/save"},
				SaveBody: workbenchdto.TargetSaveBody{
					IDKey: "id", DocumentKey: "draftDocument", VersionKey: "expectedVersion",
					PathKey: "draftPath", Extras: map[string]string{"name": "blockName"},
				},
				Caps: workbenchdto.TargetCapabilities{
					Publish: true, Build: true, Rollback: true, History: true, URL: true,
				},
			},
			note: "四种宿主的保存端点与字段映射",
		},
	}

	for _, tc := range cases {
		t.Run(tc.tsInterface, func(t *testing.T) {
			tsFields := tsInterfaceFields(t, ts, tc.tsInterface)
			if len(tsFields) == 0 {
				t.Fatalf("在 contracts.ts 里没解析到 %s 的字段：正则或文件结构变了", tc.tsInterface)
			}
			goFields := jsonKeysOf(t, tc.goSample)

			onlyTS := diff(tsFields, goFields)
			onlyGo := diff(goFields, tsFields)
			if len(onlyTS) > 0 || len(onlyGo) > 0 {
				t.Fatalf("%s 与 Go 真源不一致（%s）：\n  TS 有而 Go 没有: %v\n  Go 有而 TS 没有: %v\n"+
					"修法：改 contracts.ts 与 Go 结构体让键集合一致；只改一边会让该字段在浏览器里永远是 undefined。",
					tc.tsInterface, tc.note, onlyTS, onlyGo)
			}
		})
	}
}


// mustRaw 把 JSON 文本包成 RawMessage；样本里用它填 props。
func mustRaw(text string) json.RawMessage {
	return json.RawMessage(text)
}

// fullControl 造一个**每个字段都有值**的 Control。
//
// 必须填满：JSON 的 omitempty 会让零值字段整个消失，而这里判的是「键在不在」。
func fullControl() core.Control {
	return core.Control{
		Key: "text", Kind: core.ControlText, Label: "文本内容", Section: "content",
		Default: "默认", Min: 1, Max: 10, Step: 1, MaxLen: 100, Unit: "px",
		Options: []core.ControlOption{{Value: "a", Label: "A"}},
		Hidden:  false,
	}
}

// jsonMarshal 走全仓唯一 JSON 出口，与浏览器实际拿到的编码一致。
func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

// topLevelKeys 取对象字面量顶层的键。
func topLevelKeys(data []byte) ([]string, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out, nil
}

// tsInterfaceFields 取某个 interface 块里的字段名。
func tsInterfaceFields(t *testing.T, src, name string) []string {
	t.Helper()
	start := strings.Index(src, "export interface "+name+" {")
	if start < 0 {
		t.Fatalf("contracts.ts 里没有 export interface %s", name)
	}
	rest := src[start:]
	end := strings.Index(rest, "\n}")
	if end < 0 {
		t.Fatalf("interface %s 没有闭合的大括号", name)
	}
	block := rest[:end]

	var out []string
	for _, m := range tsInterfaceFieldRe.FindAllStringSubmatch(block, -1) {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

// jsonKeysOf 把 Go 值编码一次，取顶层 JSON 键。
func jsonKeysOf(t *testing.T, v any) []string {
	t.Helper()
	data, err := jsonMarshal(v)
	if err != nil {
		t.Fatalf("编码样本失败: %v", err)
	}
	keys, err := topLevelKeys(data)
	if err != nil {
		t.Fatalf("解析样本 JSON 失败: %v", err)
	}
	sort.Strings(keys)
	return keys
}

func diff(a, b []string) []string {
	set := make(map[string]bool, len(b))
	for _, v := range b {
		set[v] = true
	}
	var out []string
	for _, v := range a {
		if !set[v] {
			out = append(out, v)
		}
	}
	return out
}

// repoRootFromTest 从当前测试目录向上找 go.mod。
func repoRootFromTest(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("取工作目录失败: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("从 %s 向上没有找到 go.mod", dir)
		}
		dir = parent
	}
}

// 保证样本类型确实带这些字段 —— 结构体改名时这里会先红。
var (
	_ = reflect.TypeOf(core.Node{})
	_ = reflect.TypeOf(workbenchdto.EditTarget{})
)
