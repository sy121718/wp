package productdto

import "go_wp/pkg/utils"

type PublishAttemptListResp struct {
	Ready    bool                    `json:"ready"`
	Rows     []PublishAttemptRowResp `json:"rows"`
	Total    int64                   `json:"total"`
	Page     int                     `json:"page"`
	Size     int                     `json:"size"`
	NextPage int                     `json:"nextPage"`
	HasMore  bool                    `json:"hasMore"`
}

type PublishAttemptRowResp struct {
	ID              int64          `json:"id"`
	CreatedAt       utils.JSONTime `json:"createdAt"`
	Trigger         string         `json:"trigger"`
	Outcome         string         `json:"outcome"`
	Langs           []string       `json:"langs"`
	Attempts        int            `json:"attempts"`
	ArtifactVersion int64          `json:"artifactVersion"`
	ArtifactHash    string         `json:"artifactHash"`
	OperatorName    string         `json:"operatorName"`
	// ErrorText 是发布失败的可读原因，只给后台 Jet 片段渲染用；
	// JSON 消费者不拿内部异常原文（product_port_inlining_test 守这条）。
	ErrorText  string `json:"-"`
	DurationMs int64  `json:"durationMs"`
}

type PublishAttemptListReq struct {
	ProjectID string `form:"project"`
	ProductID string `form:"productId"`
	Page      int    `form:"page"`
	Size      int    `form:"size"`
	Drawer    bool   `query:"drawer,checkbox=1"`
}
