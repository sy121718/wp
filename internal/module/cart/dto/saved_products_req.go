package cartdto

type SavedQueryReq struct {
	Wishlist  bool   `form:"wishlist"`
	Compare   bool   `form:"compare"`
	ProjectID string `form:"projectId" binding:"required,uuid"`
}

type SavedChangeReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	List      string `form:"list" binding:"required,oneof=wishlist compare"`
	Operation string `form:"operation" binding:"required,oneof=add remove clear"`
	VariantID string `form:"variantId" binding:"omitempty,uuid"`
}
