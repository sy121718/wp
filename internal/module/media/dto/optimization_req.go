package mediadto

type OptimizationQuery struct {
	JobID string `form:"job" binding:"omitempty,uuid"`
}
type OptimizationStartReq struct {
	ProjectID   string   `form:"projectId" binding:"required,uuid"`
	IDs         []uint64 `form:"ids" binding:"required,min=1,max=200,dive,min=1"`
	VariantType string   `form:"variantType" binding:"required,oneof=thumb small medium full webp"`
	OperatorID  uint64   `form:"-" json:"-"`
}
type OptimizationControlReq struct {
	ID      string `form:"id" binding:"required,uuid"`
	Version int    `form:"version" binding:"required,min=1"`
}
