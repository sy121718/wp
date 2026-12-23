package pagedto

type StalePageListReq struct {
	Paged     bool
	ProjectID string

	Keyword string

	Page int

	Limit int

	OrderBy string

	Descending bool
}
