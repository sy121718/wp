package pagedto

type StalePageListReq struct {
	ProjectID string

	Keyword string

	Page int

	Limit int

	OrderBy string

	Descending bool
}
