package workbenchdto

// NavigationCreateResp 是检查器新建导航项后的数据回执。
type NavigationCreateResp struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}
