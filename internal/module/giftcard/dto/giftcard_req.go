package giftcarddto

type Query struct {
	ProjectID string `form:"projectId" binding:"omitempty,uuid"`
	SiteID    string `form:"siteId" binding:"omitempty,uuid"`
	UserID    uint64 `form:"userId"`
	CardID    string `form:"cardId" binding:"omitempty,uuid"`
	Page      int    `form:"page"`
}
type IssueReq struct {
	RequestID string `form:"requestId" binding:"required,uuid"`
	ProjectID string `form:"projectId" binding:"required,uuid"`
	SiteID    string `form:"siteId" binding:"required,uuid"`
	UserID    uint64 `form:"userId" binding:"required,min=1"`
	Name      string `form:"name" binding:"required,max=60"`
	Currency  string `form:"currency" binding:"required,len=3"`
	Amount    string `form:"amount" binding:"required,max=22"`
	Days      int    `form:"days" binding:"required,min=1,max=3650"`
	Reason    string `form:"reason" binding:"required,max=250"`
}
type ChangeReq struct {
	RequestID string `form:"requestId" binding:"required,uuid"`
	ProjectID string `form:"projectId" binding:"required,uuid"`
	SiteID    string `form:"siteId" binding:"required,uuid"`
	CardID    string `form:"cardId" binding:"required,uuid"`
	Action    string `form:"action" binding:"required,oneof=top_up freeze unfreeze extend"`
	Amount    string `form:"amount" binding:"max=22"`
	Days      int    `form:"days" binding:"min=0,max=3650"`
	Reason    string `form:"reason" binding:"required,max=250"`
}
