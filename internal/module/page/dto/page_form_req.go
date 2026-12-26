package pagedto

type PageLangFormReq struct {
	PageID string `form:"pageId"`
	Lang   string `form:"lang"`
}

type ProjectCreateFormReq struct {
	Name        string `form:"name"`
	Domain      string `form:"domain"`
	DefaultLang string `form:"defaultLang"`
	ThemeName   string `form:"themeName"`
}

type PageCreateFormReq struct {
	ProjectID   string `form:"projectId"`
	SiteID      string `form:"siteId"`
	DraftPath   string `form:"draftPath"`
	BlueprintID string `form:"blueprintId"`
}

type PageDeleteFormReq struct {
	ID string `form:"id"`
}

// 行列表必须带 form tag：契约生成器按它出线上字段表，缺 tag 会回落到 Go 字段名
// （RowContext），与模板真实提交的 rowContext 对不上。
type PageTranslationsSaveFormReq struct {
	PageID     string   `form:"pageId"`
	Lang       string   `form:"lang"`
	RowContext []string `form:"rowContext"`
	RowSource  []string `form:"rowSource"`
	RowHash    []string `form:"rowHash"`
	RowTarget  []string `form:"rowTarget"`
}

type PageHistoryRestoreFormReq struct {
	PageID  string `form:"pageId"`
	Version string `form:"version"`
}
