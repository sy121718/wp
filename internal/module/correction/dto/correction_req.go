package correctiondto

import "strings"

// CorrectForm 是更正抽屉提交的表单。
// 字段用平行数组 fieldKey / fieldValue 扁平提交：列名白名单由 service 按 DocSpec 校验，
// 控制器不手读请求体、不拼动态字段名。
type CorrectForm struct {
	ProjectID     string   `form:"projectId"`
	DocType       string   `form:"docType"`
	DocID         string   `form:"docId"`
	Reason        string   `form:"reason"`
	FieldKey      []string `form:"fieldKey"`
	FieldValue    []string `form:"fieldValue"`
	AttachmentIDs []int64  `form:"attachmentIds"`
}

// Changes 把平行数组成对收成「列名 → 值」。
func (f *CorrectForm) Changes() map[string]string {
	out := make(map[string]string, len(f.FieldKey))
	for i, key := range f.FieldKey {
		k := strings.TrimSpace(key)
		if k == "" || i >= len(f.FieldValue) {
			continue
		}
		out[k] = f.FieldValue[i]
	}
	return out
}
