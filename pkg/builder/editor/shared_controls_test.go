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

func TestInspectorPanelFourSharedControlFamiliesAndNoAdminWriteLeak(t *testing.T) {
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

	vars := make(engine.VarMap)
	vars.Set("t", func(_, fb string, _ ...any) string { return fb })

	data := map[string]any{
		"NodeID": "node-hero-1",
		"Sections": []editor.InspectorSection{
			{
				Key:  "style",
				Open: true,
				Used: 4,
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
}
