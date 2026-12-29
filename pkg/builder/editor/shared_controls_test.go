package editor_test

import (
	"bytes"
	"io"
	"io/fs"
	"strings"
	"testing"

	"go_wp/pkg/builder/editor"
	engine "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
)

type inspectorLoader struct {
	editorFS fs.FS
	uiFS     fs.FS
}

func (l inspectorLoader) Open(name string) (io.ReadCloser, error) {
	clean := strings.TrimPrefix(name, "/")
	if f, err := l.editorFS.Open(clean); err == nil {
		return f, nil
	}
	return l.uiFS.Open(clean)
}

func (l inspectorLoader) Exists(name string) bool {
	f, err := l.Open(name)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func inspectorTemplate(t *testing.T) *engine.Template {
	t.Helper()
	edSub, err := fs.Sub(editor.TemplatesFS(), "fragments")
	if err != nil {
		t.Fatalf("fs.Sub: %v", err)
	}
	set := engine.NewSet(inspectorLoader{editorFS: edSub, uiFS: ui.TemplatesFS()}, viewjet.WithAdminSugar())
	viewjet.InjectGlobalsForTest(set)

	tpl, err := set.GetTemplate("inspector_panel.html")
	if err != nil {
		t.Fatalf("compile inspector_panel.html: %v", err)
	}

	return tpl
}

func TestInspectorPanelFourSharedControlFamiliesAndNoAdminWriteLeak(t *testing.T) {
	tpl := inspectorTemplate(t)
	vars := make(engine.VarMap)
	vars.Set("t", func(_, fb string, _ ...any) string { return fb })

	data := map[string]any{
		"NodeID": "node-hero-1",
		"Sections": []editor.InspectorSection{
			{
				Key:  "style",
				Open: true,
				Fields: []editor.InspectorField{
					{Key: "props.title", UI: "text", Label: "标题", Value: "Hello"},
					{Key: "props.count", UI: "number", Label: "数量", Value: "12", Min: 0, Max: 99, Step: 1},
					{Key: "props.align", UI: "select", Label: "对齐", Value: "center", Options: []editor.InspectorOption{
						{Value: "left", Label: "左", Selected: false},
						{Value: "center", Label: "中", Selected: true},
					}},
					{Key: "props.visible", UI: "bool", Label: "显示", Bool: true},
					{Key: "props.color", UI: "color", Label: "文字色", Value: "#112233", ThemeOverride: true},
					{Key: "props.opacity", UI: "slider", Label: "不透明度", Value: "80", Min: 0, Max: 100, Step: 1, ShowIf: "props.visible==true", CondHidden: false},
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vars, data); err != nil {
		t.Fatalf("execute inspector_panel.html: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "wb-group-count") {
		t.Error("检查器分组不应携带初次渲染时的字段计数")
	}

	for _, want := range []string{
		`data-wb-path="props.title"`,
		`data-wb-path="props.count"`, `data-wb-kind="number"`,
		`data-wb-path="props.align"`, `data-wb-kind="select"`,
		`data-wb-path="props.visible"`, `data-wb-kind="bool"`, `checked`,
		`data-wb-path="props.color"`, `data-wb-kind="color"`, `data-wb-theme-reset="props.color"`,
		`data-wb-path="props.opacity"`, `class="wb-range"`, `data-wb-showif="props.visible==true"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("inspector_panel missing %q", want)
		}
	}
	for _, forbid := range []string{`data-write=`, `admin-ui.bundle`, `<form `} {
		if strings.Contains(out, forbid) {
			t.Errorf("inspector_panel leaked admin write/form marker %q", forbid)
		}
	}

	// 空选中态与条件隐藏态核验
	var emptyBuf bytes.Buffer
	if err := tpl.Execute(&emptyBuf, vars, map[string]any{"NodeID": ""}); err != nil {
		t.Fatalf("execute empty inspector_panel.html: %v", err)
	}
	if !strings.Contains(emptyBuf.String(), "wb-empty") {
		t.Errorf("expected wb-empty when NodeID empty, got %s", emptyBuf.String())
	}

	var condBuf bytes.Buffer
	condData := map[string]any{
		"NodeID": "node-hero-2",
		"Sections": []editor.InspectorSection{
			{
				Key:  "style",
				Open: true,
				Fields: []editor.InspectorField{
					{Key: "props.alt", UI: "text", Label: "替代文本", Value: "x", ShowIf: "props.visible==true", CondHidden: true},
					{Key: "props.alignSeg", UI: "segment", Label: "对齐", Value: "left", SegmentDefault: true, Options: []editor.InspectorOption{
						{Value: "left", Label: "左", Selected: true},
						{Value: "right", Label: "右", Selected: false},
					}},
				},
			},
		},
	}
	if err := tpl.Execute(&condBuf, vars, condData); err != nil {
		t.Fatalf("execute cond inspector_panel.html: %v", err)
	}
	condOut := condBuf.String()
	if !strings.Contains(condOut, `data-wb-showif="props.visible==true" hidden`) {
		t.Errorf("expected hidden conditional wrapper, got %s", condOut)
	}
	if !strings.Contains(condOut, `role="radiogroup"`) || !strings.Contains(condOut, `data-wb-seg-value="left"`) {
		t.Errorf("expected segment radiogroup for shared enum control, got %s", condOut)
	}
}

// 关闭脚本时原生落点和编辑原型仍由 Jet 输出，状态刷新不应重建控件。
func TestEditorNativeStateControls(t *testing.T) {
	set := engine.NewSet(inspectorLoader{editorFS: editor.TemplatesFS(), uiFS: ui.TemplatesFS()}, viewjet.WithAdminSugar())
	viewjet.InjectGlobalsForTest(set)
	vars := make(engine.VarMap)
	vars.Set("t", func(key, _ string, _ ...any) string { return key })
	for file, markers := range map[string][]string{
		"editor/library_panel.html": {
			`for="wb-insert-placement"`, `id="wb-insert-placement"`, `data-wb-native`, `value="root"`, `value="inside" disabled`,
			`value="before" disabled`, `value="after" disabled`, `id="wb-backup"`, `data-restore`, `data-discard`,
		},
		"editor/edit_panel.html": {`id="wb-slot-panel"`, `data-unbound`, `data-empty`, `data-wb-slot-configure`},
	} {
		tpl, err := set.GetTemplate(file)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := tpl.Execute(&buf, vars, nil); err != nil {
			t.Fatal(err)
		}
		for _, marker := range markers {
			if strings.Count(buf.String(), marker) != 1 {
				t.Errorf("%s 应仅渲染一次 %q", file, marker)
			}
		}
	}
}
