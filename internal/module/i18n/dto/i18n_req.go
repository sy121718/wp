package i18ndto

import (
	"strings"
	"unicode/utf8"

	i18nenums "go_wp/internal/module/i18n/enums"
)

const (
	i18nKeyMaxLen      = 100
	i18nLangMaxLen     = 10
	i18nCategoryMaxLen = 20
	i18nRemarkMaxLen   = 200
)

// I18nWriteReq 是词条页面的标准表单输入，批量动作必须显式声明。
type I18nWriteReq struct {
	Action   string   `form:"action" binding:"required,oneof=create update delete bulkDelete restoreDefault"`
	Key      string   `form:"key" binding:"omitempty,max=400"`
	Lang     string   `form:"lang" binding:"omitempty,max=40"`
	Value    string   `form:"value"`
	Category string   `form:"category" binding:"omitempty,max=80"`
	Remark   string   `form:"remark" binding:"omitempty,max=800"`
	IDs      []string `form:"ids"`
}

// Validate 校验不同动作的基础必填字段与 sys_i18n 列长约束（按 Unicode 字符数计，对齐 PostgreSQL varchar(N)），不改写词条内容。
func (req *I18nWriteReq) Validate() error {
	if req.Action == "bulkDelete" {
		return nil
	}
	key := strings.TrimSpace(req.Key)
	if key == "" {
		return i18nenums.Err(i18nenums.ErrI18nKeyEmpty)
	}
	if utf8.RuneCountInString(key) > i18nKeyMaxLen {
		return i18nenums.BadRequest()
	}
	lang := strings.TrimSpace(req.Lang)
	if lang == "" {
		return i18nenums.Err(i18nenums.ErrI18nLangEmpty)
	}
	if utf8.RuneCountInString(lang) > i18nLangMaxLen {
		return i18nenums.BadRequest()
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Category)) > i18nCategoryMaxLen {
		return i18nenums.BadRequest()
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Remark)) > i18nRemarkMaxLen {
		return i18nenums.BadRequest()
	}
	if req.Action != "delete" && req.Action != "restoreDefault" && strings.TrimSpace(req.Value) == "" {
		return i18nenums.Err(i18nenums.ErrI18nValueEmpty)
	}
	return nil
}

// I18nListReq 是词条列表页的查询串输入。
//
// 列表按 item_key 聚合：Customized 只看运营改过译文的 key，MissingLang 只看该语言缺译的 key。
type I18nListReq struct {
	Page         int      `form:"page" binding:"omitempty,gte=1" validate:"omitempty,gte=1"`
	Keyword      string   `form:"keyword" binding:"omitempty,max=100" validate:"omitempty,max=100"`
	Category     string   `form:"-" validate:"omitempty,max=50"`
	Categories   []string `form:"category" validate:"omitempty,dive,max=50"`
	Scope        string   `form:"-" validate:"omitempty,max=20"`
	Scopes       []string `form:"scope" validate:"omitempty,dive,max=20"`
	Customized   string   `form:"customized" binding:"omitempty,oneof=1" validate:"omitempty,oneof=1"`
	MissingLang  string   `form:"-" validate:"omitempty,max=20"`
	MissingLangs []string `form:"missing" validate:"omitempty,dive,max=20"`
}

// I18nEditReq 按 key 与语言精确读取一条词条。
type I18nEditReq struct {
	Key  string `form:"key" binding:"required"`
	Lang string `form:"lang" binding:"required"`
}
