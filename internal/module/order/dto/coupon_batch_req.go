package orderdto

type CouponBatchCreateReq struct {
	ProjectID       string   `form:"projectId" json:"projectId" validate:"required,uuid"`
	TemplateID      uint64   `form:"templateId" json:"templateId" validate:"required"`
	RequestID       string   `form:"requestId" json:"requestId" validate:"required,max=64"`
	Count           int      `form:"count" json:"count" validate:"min=1,max=200"`
	Prefix          string   `form:"prefix" json:"prefix" validate:"max=20"`
	RecipientEmails []string `form:"recipientEmails" json:"recipientEmails"`
	OperatorID      uint64   `form:"-" json:"-"`
}
type CouponBatchQueryReq struct {
	Page       int    `form:"page" json:"page"`
	TemplateID uint64 `form:"templateId" json:"templateId"`
	ProjectID  string `form:"projectId" json:"projectId"`
	ID         string `form:"id" json:"id"`
}
