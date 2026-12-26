package maildto

type CampaignChoice struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

type CampaignOptions struct {
	Page           int   `json:"page"`
	PageSize       int   `json:"pageSize"`
	AccountsTotal  int64 `json:"accountsTotal"`
	TemplatesTotal int64 `json:"templatesTotal"`
	SegmentsTotal  int64 `json:"segmentsTotal"`

	Accounts  []CampaignChoice `json:"accounts"`
	Templates []CampaignChoice `json:"templates"`
	Segments  []CampaignChoice `json:"segments"`
}
