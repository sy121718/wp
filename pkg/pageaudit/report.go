// Package pageaudit 对编译完成的页面和本地资源做离线检查。
package pageaudit

import "net/http"

// Input 的资源根来自发布环境，页面提供的 URL 无权修改根或触发网络请求。
type Input struct {
	HTML        []byte
	Path        string
	Static      http.FileSystem
	StorageRoot string
	AssetRoot   string
	MediaBase   string
}

// Report 中的字节数取自未压缩的产物，外部资源与页面内联内容不重复计入。
type Report struct {
	Passed        bool    `json:"passed"`
	Checks        int     `json:"checks"`
	HTMLBytes     int     `json:"htmlBytes"`
	ResourceBytes int64   `json:"resourceBytes"`
	Resources     int     `json:"resources"`
	GEO           int     `json:"geo"`
	Issues        []Issue `json:"issues"`
}

// Issue 仅返回受限的定位信息，不携带正文、查询参数或文件系统路径。
type Issue struct {
	Category string  `json:"category"`
	Kind     string  `json:"kind"`
	Blocking bool    `json:"blocking"`
	NodeID   string  `json:"nodeId,omitempty"`
	Resource string  `json:"resource,omitempty"`
	Value    float64 `json:"value,omitempty"`
}
