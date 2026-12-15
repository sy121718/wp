package analyticsdto

// PathViewsReq 是按路径集合查浏览量（PV/UV）的请求。
type PathViewsReq struct {
	ProjectID string
	Paths     []string
	From      string
	To        string
}

// PathViewsResp 是按路径的浏览量结果（键为 path）。
type PathViewsResp struct {
	From  string
	To    string
	Paths map[string]PathCount
}
