package productdto

type PublicProductOptionsReq struct {
	ProjectID string `form:"-"`
	ProductID string `form:"productId" binding:"required,uuid"`
	Lang      string `form:"lang" binding:"max=35"`
}
