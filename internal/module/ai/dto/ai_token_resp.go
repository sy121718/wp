package aidto

import (
	"go_wp/pkg/utils"
)

type TokenItem struct {
	ID int64 `json:"id"`

	Name   string `json:"name"`
	UserID int64  `json:"userId"`

	TokenPrefix string `json:"tokenPrefix"`

	Scopes    []string `json:"scopes"`
	Status    int16    `json:"status"`
	Kind      string   `json:"kind"`
	ProjectID string   `json:"projectId"`
	SessionID int64    `json:"sessionId"`

	ExpiresAt    *utils.JSONTime `json:"expiresAt,omitempty"`
	LastUsedTime *utils.JSONTime `json:"lastUsedTime,omitempty"`
	RevokedTime  *utils.JSONTime `json:"revokedTime,omitempty"`
	CreateTime   utils.JSONTime  `json:"createTime"`
}

type TokenCreateResp struct {
	Token string    `json:"token"`
	Item  TokenItem `json:"item"`
}

// TokenRow 是令牌行的模板事实形状：显示格式由模板决定。
type TokenRow struct {
	ID        int64
	Name      string
	Prefix    string
	Scopes    []string
	Status    int16
	Revoked   bool
	LastUsed  *utils.JSONTime
	ExpiresAt *utils.JSONTime
}
