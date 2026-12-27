package seodto

// ConnTestResp 是一次「连通性自检」的结果：只回答通不通、看到几个资源。
//
// 刻意不带任何响应原文：上游返回体里可能有账号名、项目编号甚至 token 片段，
// 页面要的只是「能不能用、看见了几个站点」。
type ConnTestResp struct {
	// Provider 是 dataforseo / google，模板据此选文案。
	Provider string
	// OK 为真表示握手成功。
	OK bool
	// GSCCount / GA4Count 只在 google 上有意义。
	GSCCount int
	GA4Count int
	// Balance 是 DataForSEO 账户余额（美元），仅在 OK 时填充。
	Balance      float64
	BalanceKnown bool
	Reason       string
}
