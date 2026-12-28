package orderdto

import "go_wp/pkg/pagination"

type CustomerRfmItem struct {
	UserID int64 `json:"userId"`

	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`

	LastOrderAt string `json:"lastOrderAt"`

	RecencyDays int `json:"recencyDays"`

	Frequency int64 `json:"frequency"`

	MonetaryCents int64 `json:"monetaryCents"`

	RScore     int     `json:"rScore"`
	FScore     int     `json:"fScore"`
	MScore     int     `json:"mScore"`
	TotalScore int     `json:"totalScore"`
	ScorePct   float64 `json:"scorePct,omitempty"`

	Segment string `json:"segment"`
}

// CustomerRfmScoreRow 是 R / F / M 三个维度按同一分值合并后的分布行（5 → 1）。
type CustomerRfmScoreRow struct {
	Score       int   `json:"score"`
	Recency     int64 `json:"recency"`
	Frequency   int64 `json:"frequency"`
	Monetary    int64 `json:"monetary"`
	MonetaryMin int64 `json:"monetaryMin"`
}

type CustomerRfmSegment struct {
	Key           string  `json:"key"`
	Count         int64   `json:"count"`
	SharePct      float64 `json:"sharePct"`
	PriorSharePct float64 `json:"-"` // 当前分层之前的累计客户占比
}

type CustomerRfmResp struct {
	Segments    []CustomerRfmSegment   `json:"segments"`
	ScoreSeries []*CustomerRfmScoreRow `json:"scoreSeries,omitempty"`

	Pagination pagination.Page `json:"-"`
	ProjectID  string          `json:"projectId"`
	From       string          `json:"from"`
	To         string          `json:"to"`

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
	// ScoreRows 是 Dimensions 按分值合并后的视图行（5 → 1）。
	ScoreRows []*CustomerRfmScoreRow `json:"scoreRows,omitempty"`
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
}

// CustomerRfmDimension 是一个维度的分段分布：key 是 recency / frequency / monetary。
type CustomerRfmDimension struct {
	Key     string               `json:"key"`
	Buckets []*CustomerRfmBucket `json:"buckets"`
}
