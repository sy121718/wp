package userdto

import "go_wp/pkg/utils"

// CustomerBasic 是跨模块消费与下拉选择共用的客户基础投影（不拉登录痕迹/扩展元数据）。
type CustomerBasic struct {
	ID           uint64          `json:"id"`
	Username     string          `json:"username"`
	Email        string          `json:"email"`
	Nickname     string          `json:"nickname"`
	DisplayName  string          `json:"displayName"`
	Status       int             `json:"status"`
	RegisteredAt *utils.JSONTime `json:"registeredAt,omitempty"`
}
