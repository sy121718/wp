package contentdto

type ArticleHistoryQuery struct {
	ProjectID string `query:"projectId,trim" binding:"required,uuid"`
	ID        string `query:"id,trim" binding:"required,uuid"`
	Page      int    `query:"page" binding:"min=0"`
}
