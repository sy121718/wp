package core

import (
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"
)

// TestParseControlsNumericSelect 验证整型枚举字段（如 multicard.ColumnsTablet int）
// 标记 Numeric=true 并透传到 SchemaJSON，而字符串枚举保持 Numeric=false 且 JSON 省略零值。
func TestParseControlsNumericSelect(t *testing.T) {
	type sampleProps struct {
		ColumnsTablet int    `json:"columnsTablet,omitempty" ct:"select,label=平板列数,options=1:1列|2:2列|3:3列"`
		CountUint     uint16 `json:"countUint,omitempty" ct:"select,label=无符号列数,options=2:2|4:4"`
		Mode          string `json:"mode,omitempty" ct:"select,label=模式,options=grid:网格|list:列表"`
	}

	controls, err := ParseControls(&sampleProps{})
	if err != nil {
		t.Fatalf("ParseControls 失败: %v", err)
	}
	byKey := map[string]Control{}
	for _, c := range controls {
		byKey[c.Key] = c
	}
	if !byKey["columnsTablet"].Numeric {
		t.Fatalf("int select 字段应标记 Numeric=true: %+v", byKey["columnsTablet"])
	}
	if !byKey["countUint"].Numeric {
		t.Fatalf("uint16 select 字段应标记 Numeric=true: %+v", byKey["countUint"])
	}
	if byKey["mode"].Numeric {
		t.Fatalf("string select 字段不应标记 Numeric=true: %+v", byKey["mode"])
	}

	raw, err := SchemaJSON(&sampleProps{})
	if err != nil {
		t.Fatalf("SchemaJSON 失败: %v", err)
	}
	s := string(raw)
	if !strings.Contains(s, `"numeric":true`) {
		t.Fatalf("SchemaJSON 应为整型 select 输出 numeric:true，实际: %s", s)
	}
	if strings.Contains(s, `"numeric":false`) {
		t.Fatalf("SchemaJSON 不应输出零值 numeric:false，实际: %s", s)
	}

	// 验证前端数值写回（选中 2 或清空回默认 0）100% 合法反序列化到 Go int 字段。
	var pSelected sampleProps
	if err := json.Unmarshal([]byte(`{"columnsTablet":2}`), &pSelected); err != nil || pSelected.ColumnsTablet != 2 {
		t.Fatalf("数值 2 反序列化到 int 失败: err=%v got=%d", err, pSelected.ColumnsTablet)
	}
	var pDefault sampleProps
	if err := json.Unmarshal([]byte(`{"columnsTablet":0}`), &pDefault); err != nil || pDefault.ColumnsTablet != 0 {
		t.Fatalf("数值 0 反序列化到 int 失败: err=%v got=%d", err, pDefault.ColumnsTablet)
	}
}
