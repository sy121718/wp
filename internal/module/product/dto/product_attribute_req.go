package productdto

type CreateAttributeReq struct {
	ProjectID   string              `json:"projectId" form:"projectId"`
	Key         string              `json:"key" form:"key"`
	Name        string              `json:"name" form:"name" binding:"required"`
	IsVariation *bool               `json:"isVariation" form:"isVariation"`
	Sort        int                 `json:"sort" form:"sort"`
	Values      []AttributeValueReq `json:"values" form:"-"`
}

type UpdateAttributeReq struct {
	ID          string  `json:"id" form:"id" binding:"required"`
	ProjectID   string  `json:"projectId" form:"projectId"`
	Key         *string `json:"key" form:"key"`
	Name        *string `json:"name" form:"name"`
	IsVariation *bool   `json:"isVariation" form:"isVariation"`
	Sort        *int    `json:"sort" form:"sort"`
}

type SetAttributeValuesReq struct {
	ID        string              `json:"id" form:"id" binding:"required"`
	ProjectID string              `json:"projectId" form:"projectId"`
	Values    []AttributeValueReq `json:"values" form:"-"`
}

type AttributeValueReq struct {
	ID      string `json:"id" form:"id"`
	Key     string `json:"key" form:"key"`
	Label   string `json:"label" form:"label" binding:"required"`
	Sort    int    `json:"sort" form:"sort"`
	Enabled *bool  `json:"enabled" form:"enabled"`
}

type GetAttributeReq struct {
	ID        string `form:"id" binding:"required"`
	ProjectID string `form:"projectId"`
}

type ListAttributeReq struct {
	ProjectID string `form:"projectId"`
	Keyword   string `form:"keyword"`
	Variation string `form:"variation"`
	Page      int    `form:"page"`
	Size      int    `form:"size"`
}

type DeleteAttributeReq struct {
	ID        string `json:"id" form:"id" binding:"required"`
	ProjectID string `json:"projectId" form:"projectId"`
}
