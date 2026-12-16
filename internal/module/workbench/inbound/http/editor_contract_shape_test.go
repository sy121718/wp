package workbenchhttp

import (
	"reflect"
	"testing"

	workbenchdto "go_wp/internal/module/workbench/dto"
	json "go_wp/pkg/jsonx"
)

func TestCanvasMetaJSONKeepsExplicitEmptyPageTheme(t *testing.T) {
	meta := workbenchdto.CanvasMeta{ThemeID: new(""), ThemeSettings: new(json.RawMessage(nil))}
	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["themeId"]) != `""` || string(fields["themeSettings"]) != "null" {
		t.Fatalf("页面没有主题时仍应输出空 ID 和 null 设置：%s", raw)
	}
}

func TestEditTargetJSONShape(t *testing.T) {
	cases := []struct {
		kind     string
		saveBody map[string]any
		publish  bool
	}{
		{EditTargetPage, map[string]any{"idKey": "id", "documentKey": "draftDocument", "versionKey": "expectedVersion", "pathKey": "draftPath"}, true},
		{EditTargetBlock, map[string]any{"idKey": "id", "documentKey": "document", "versionKey": "expectedVersion", "extras": map[string]any{"name": "blockName"}}, false},
		{EditTargetTemplate, map[string]any{"idKey": "id", "documentKey": "draftDocument", "versionKey": "expectedVersion"}, false},
		{EditTargetInstance, map[string]any{"idKey": "id", "documentKey": "draftDocument", "versionKey": "expectedVersion", "extras": map[string]any{"projectId": "projectId"}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			raw, err := json.Marshal(workbenchTargetOf(tc.kind))
			if err != nil {
				t.Fatal(err)
			}
			var wire struct {
				Type     string         `json:"type"`
				SaveBody map[string]any `json:"saveBody"`
				Caps     map[string]any `json:"caps"`
			}
			if err := json.Unmarshal(raw, &wire); err != nil {
				t.Fatal(err)
			}
			if wire.Type != tc.kind || !reflect.DeepEqual(wire.SaveBody, tc.saveBody) {
				t.Fatalf("%s 的保存映射（含可选键）应为 %v；实际 %s", tc.kind, tc.saveBody, raw)
			}
			if got, ok := wire.Caps["publish"].(bool); !ok || got != tc.publish {
				t.Fatalf("发布能力必须显式编码为 %t，实际 %s", tc.publish, raw)
			}
		})
	}
}
