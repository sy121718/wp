package correctiondto

import (
	correctioncontract "go_wp/internal/module/correction/contract"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"strings"
)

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

func (f *CorrectForm) Validate() error {
	if len(f.FieldKey) == 0 || len(f.FieldKey) != len(f.FieldValue) || len([]rune(f.Reason)) > 500 {
		return facing.New(enums.ErrInvalidParams)
	}
	seen := map[string]bool{}
	for _, key := range f.FieldKey {
		if strings.TrimSpace(key) == "" || seen[key] {
			return facing.New(enums.ErrInvalidParams)
		}
		seen[key] = true
	}
	return nil
}

func (f *CorrectForm) Request(operatorID, operatorName string) *correctioncontract.CorrectReq {
	changes := make(map[string]string, len(f.FieldKey))
	for i, key := range f.FieldKey {
		changes[key] = f.FieldValue[i]
	}
	return &correctioncontract.CorrectReq{ProjectID: f.ProjectID, DocType: f.DocType, DocID: f.DocID, Reason: f.Reason, AttachmentIDs: f.AttachmentIDs, Changes: changes, OperatorID: operatorID, OperatorName: operatorName}
}
