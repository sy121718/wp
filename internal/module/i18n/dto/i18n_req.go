package i18ndto

import (
	"strings"

	i18nenums "go_wp/internal/module/i18n/enums"
)

// I18nWriteReq 是词条页面的标准表单输入，批量动作必须显式声明。
type I18nWriteReq struct {
	Action   string   `form:"action" binding:"required,oneof=create update delete bulkDelete"`
	Key      string   `form:"key"`
	Lang     string   `form:"lang"`
	Value    string   `form:"value"`
	Category string   `form:"category"`
	Remark   string   `form:"remark"`
	IDs      []string `form:"ids"`
}

// Validate 校验不同动作的基础必填字段，不改写词条内容。
func (req *I18nWriteReq) Validate() error {
	if req.Action == "bulkDelete" {
		return nil
	}
	if strings.TrimSpace(req.Key) == "" {
		return i18nenums.Err(i18nenums.ErrI18nKeyEmpty)
	}
	if strings.TrimSpace(req.Lang) == "" {
		return i18nenums.Err(i18nenums.ErrI18nLangEmpty)
	}
	if req.Action != "delete" && strings.TrimSpace(req.Value) == "" {
		return i18nenums.Err(i18nenums.ErrI18nValueEmpty)
	}
	return nil
}

// I18nListReq 是词条列表页的查询串输入。
type I18nListReq struct {
	Page     int    `form:"page" binding:"omitempty,gte=1" validate:"omitempty,gte=1"`
	Keyword  string `form:"keyword" binding:"omitempty,max=100" validate:"omitempty,max=100"`
	Lang     string `form:"lang" binding:"omitempty,max=20" validate:"omitempty,max=20"`
	Category string `form:"category" binding:"omitempty,max=50" validate:"omitempty,max=50"`
}

func (r *I18nListReq) GetPage() int {
	if r.Page < 1 {
		return 1
	}
	return r.Page
}

// I18nEditReq 按 key 与语言精确读取一条词条。
type I18nEditReq struct {
	Key  string `form:"key" binding:"required"`
	Lang string `form:"lang" binding:"required"`
}
