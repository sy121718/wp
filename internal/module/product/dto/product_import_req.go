package productdto

type DraftRowReq struct {
	Name  string `json:"name" binding:"required,max=200"`
	SKU   string `json:"sku" binding:"required,max=100"`
	Slug  string `json:"slug" binding:"required,max=200"`
	Price string `json:"price" binding:"required,max=24"`
}

type ImportDraftsReq struct {
	ProjectID  string     `json:"projectId"`
	Rows       []DraftRowReq `json:"rows" binding:"required,min=1,max=100,dive"`
	OperatorID string     `json:"-"`
}

type ImportDraftsResp struct {
	Rows    []DraftRowReq `json:"rows"`
	Created int        `json:"created"`
}
