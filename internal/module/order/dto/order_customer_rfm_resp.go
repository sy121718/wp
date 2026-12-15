package orderdto

type CustomerRfmItem struct {
	UserID int64 `json:"userId"`

	LastOrderAt string `json:"lastOrderAt"`

	RecencyDays int `json:"recencyDays"`

	Frequency int64 `json:"frequency"`

	MonetaryCents int64 `json:"monetaryCents"`

	MonetaryLabel string `json:"monetaryLabel"`

	RScore     int `json:"rScore"`
	FScore     int `json:"fScore"`
	MScore     int `json:"mScore"`
	TotalScore int `json:"totalScore"`

	Segment string `json:"segment"`

	SegmentLabel string `json:"segmentLabel"`
}

type CustomerRfmResp struct {
	ProjectID string `json:"projectId"`
	From      string `json:"from"`
	To        string `json:"to"`

	Customers int64 `json:"customers"`
	Vip       int64 `json:"vip"`
	Potential int64 `json:"potential"`
	LowValue  int64 `json:"lowValue"`

	Total int64             `json:"total"`
	Page  int               `json:"page,omitempty"`
	Limit int               `json:"limit,omitempty"`
	Items []CustomerRfmItem `json:"items"`

	// Dimensions 是 R / F / M 三个维度各自 1-5 分的客户数分布（与列表里的分数同源）。
	Dimensions []*CustomerRfmDimension `json:"dimensions"`
}

type CustomerRfmSegmentIDsResp struct {
	ProjectID string `json:"projectId"`
	From      string `json:"from"`
	To        string `json:"to"`
	Segment   string `json:"segment"`

	UserIDs []int64 `json:"userIds"`

	Total int64 `json:"total"`
}

// CustomerRfmBucket 是 R / F / M 某个分值上的客户数；M 档另带该档最小金额（分）。
type CustomerRfmBucket struct {
	Score       int   `json:"score"`
	Customers   int64 `json:"customers"`
	MinMonetary int64 `json:"minMonetary"`

	MinMonetaryLabel string `json:"minMonetaryLabel"`
}

// CustomerRfmDimension 是一个维度的分段分布：key 是 recency / frequency / monetary。
type CustomerRfmDimension struct {
	Key     string               `json:"key"`
	Buckets []*CustomerRfmBucket `json:"buckets"`
}
