package userdto

import (
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

type CustomerResp struct {
	Actionable, CanUnlock, CanClearFailures bool   `json:"-"`
	NextStatus                              int    `json:"-"`
	ID                                      uint64 `json:"id"`
	Username                                string `json:"username"`
	Email                                   string `json:"email"`
	Nickname                                string `json:"nickname"`
	DisplayName                             string `json:"displayName"`
	Avatar                                  string `json:"avatar"`
	Status                                  int    `json:"status"`

	EmailVerified     bool            `json:"emailVerified"`
	RegisteredAt      *utils.JSONTime `json:"registeredAt"`
	RegisteredAtText  string          `json:"registeredAtText"`
	RegisterIP        string          `json:"registerIp"`
	RegisterLocation  string          `json:"registerLocation"`
	LastLoginTime     *utils.JSONTime `json:"lastLoginTime"`
	LastLoginTimeText string          `json:"lastLoginTimeText"`
	LastLoginIP       string          `json:"lastLoginIp"`
	LastLoginLocation string          `json:"lastLoginLocation"`

	Locked            bool            `json:"locked"`
	LockedUntilTime   *utils.JSONTime `json:"lockedUntilTime"`
	LockedUntilText   string          `json:"lockedUntilText"`
	LoginFailureCount int             `json:"loginFailureCount"`
}

type CustomerListResp struct {
	Pagination pagination.Page `json:"-"`
	List       []*CustomerResp `json:"list"`
	Total      int64           `json:"total"`
	Page       int             `json:"page,omitempty"`
	Limit      int             `json:"limit,omitempty"`

	Counters CustomerCounters `json:"counters"`
}

type CustomerCounters struct {
	Total      int64 `json:"total"`
	Active     int64 `json:"active"`
	Disabled   int64 `json:"disabled"`
	Pending    int64 `json:"pending"`
	Locked     int64 `json:"locked"`
	Verified   int64 `json:"verified"`
	Unverified int64 `json:"unverified"`
}

type CustomerStatusResp struct {
	CustomerID uint64 `json:"customerId"`
	Status     int    `json:"status"`

	// MsgKey 是本次操作对应的消息事实 key；控制器只把它交给共享成功出口。
	MsgKey string `json:"-"`
}

type CustomerUnlockResp struct {
	CustomerID uint64 `json:"customerId"`

	Unlocked bool `json:"unlocked"`

	Cleared bool `json:"cleared"`

	// MsgKey 是本次操作对应的消息事实 key；控制器只把它交给共享成功出口。
	MsgKey string `json:"-"`
}

// CustomerCreateResp 是「新建客户」的回执事实。
// Password 只在服务端生成时非空，且只回给这一次的界面回执 —— 不写日志、不入库明文。
type CustomerCreateResp struct {
	CustomerID uint64 `json:"customerId"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	Password   string `json:"-"`
	// Generated 表示密码由服务端生成（界面要把它显示出来让运营转交）。
	Generated bool `json:"-"`
}
