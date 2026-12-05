package workbenchdto

// ArticleSearchReq 是检查器「指定文章」选择器的搜索入参。
//
// 两种取法：q 为空取最近更新的文章；ids 非空时按 id 回填标题
// （作者重开面板要看到已选文章叫什么，而不是一串 uuid）。
type ArticleSearchReq struct {
	ProjectID string   `json:"projectId"`
	Q         string   `json:"q"`
	Limit     int      `json:"limit"`
	IDs       []string `json:"ids"`
}
