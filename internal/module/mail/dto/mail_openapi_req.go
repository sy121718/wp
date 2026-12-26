package maildto

type CampaignCatalogQuery struct {
	Page int `form:"page" binding:"min=0,max=10000"`
}

type CampaignDraftReq struct {
	Name       string `json:"name" binding:"required,max=150"`
	Subject    string `json:"subject" binding:"required,max=255"`
	AccountID  uint64 `json:"accountId" binding:"required,min=1,max=9007199254740991"`
	TemplateID uint64 `json:"templateId" binding:"required,min=1,max=9007199254740991"`
	SegmentID  uint64 `json:"segmentId" binding:"required,min=1,max=9007199254740991"`
}

type CampaignSubjectReq struct {
	ID              uint64 `json:"id" binding:"required,min=1,max=9007199254740991"`
	ExpectedSubject string `json:"expectedSubject" binding:"required,max=255"`
	Subject         string `json:"subject" binding:"required,max=255"`
}
