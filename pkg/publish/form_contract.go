package publish

import (
	"fmt"
	"strings"

	json "go_wp/pkg/jsonx"
)

// FormField 只保存收件需要的约束，不保存控件、标签或整份节点文档。
type FormField struct {
	Name        string   `json:"name"`
	Required    bool     `json:"required,omitempty"`
	MaxLength   int      `json:"maxLength,omitempty"`
	Options     []string `json:"options,omitzero"`
	ShowIfField string   `json:"showIfField,omitempty"`
	ShowIfValue string   `json:"showIfValue,omitempty"`
}

// FormContract 标识一张实际渲染的表单，而不是原始文档里的可复用节点。
type FormContract struct {
	Instance string      `json:"instance"`
	Fields   []FormField `json:"fields"`
}

// FormRecorder 是单次发布、单个语言专用的渲染接缝；构建器不能改 Manifest 的其他字段。
type FormRecorder struct {
	manifest  *Manifest
	instances map[string]int
}

// FormRecorder 返回实际渲染使用的实例记录器；只在成功输出表单时产生声明。
func (m *Manifest) FormRecorder() *FormRecorder {
	return &FormRecorder{manifest: m, instances: make(map[string]int)}
}

// Path 返回本产物真正激活的路径，不使用导航高亮或草稿路径。
func (r *FormRecorder) Path() string { return r.manifest.CanonicalPath }

// Record 记录一张表单；版本取来源、工程、URL/语言、展开实例和渲染输入，不含最终产物哈希。
func (r *FormRecorder) Record(projectID, nodeID string, inputs []byte, fields []FormField) (string, error) {
	m := r.manifest
	r.instances[nodeID]++
	instance := nodeID
	if n := r.instances[nodeID]; n > 1 {
		instance = fmt.Sprintf("%s:%d", nodeID, n)
	}
	if projectID == "" || m.SourceID == "" || m.CanonicalPath == "" || m.Lang == "" || instance == "" {
		return "", fmt.Errorf("表单缺少发布来源")
	}
	decl := FormContract{Instance: instance, Fields: fields}
	raw, err := json.Marshal(decl)
	if err != nil {
		return "", err
	}
	key := SHA256([]byte(strings.Join([]string{"site-form-v1", projectID, m.SourceType, m.SourceID, m.CanonicalPath, m.Lang, SHA256(inputs), string(raw)}, "\x00")))
	if m.Forms == nil {
		m.Forms = make(map[string]FormContract)
	}
	m.Forms[key] = decl
	return key, nil
}
