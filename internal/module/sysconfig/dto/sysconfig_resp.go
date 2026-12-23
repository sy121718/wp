package sysconfigdto

import (
	"time"

	"go_wp/pkg/utils"
)

type DictOption struct {
	Code string `json:"code"`

	Label string `json:"label"`

	Symbol string `json:"symbol,omitempty"`

	UIAvailable bool `json:"uiAvailable"`
}

type CountryOption struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type Group struct {
	Key string `json:"key"`

	Name string `json:"name"`

	Data map[string]any `json:"data"`

	Remark string `json:"remark"`

	Status int `json:"status"`

	Version int64 `json:"version"`

	UpdateTime utils.JSONTime `json:"updateTime"`
}

// CDNSettings 是边缘缓存与 Cloudflare 自动刷新的归一化运行态配置（内存持有，不直接原样输出密钥给前端）。
type CDNSettings struct {
	Configured     bool
	EdgeMaxAge     int
	CFEnabled      bool
	CFAPIToken     string
	CFHasToken     bool
	CFZoneID       string
	CFZoneMap      map[string]string
	CFZoneMapText  string
	CFScheme       string
	CFDebounce     time.Duration
	CFDebounceText string
}
